package ata

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// makers are the first digits of the hardware addresses that the adapters' maker has.
var makers = regexp.MustCompile(`^(?:000b82|c074ad|ec74d7|144cff)[0-9a-f]{6}$`)

// ErrLocked says that an adapter has heard too many wrong passwords. It listens again after a few minutes, or after it
// was unplugged.
var ErrLocked = errors.New("the adapter takes no password right now")

// ErrSilent says that no adapter answers at that address. A new one needs a few minutes after it got power.
var ErrSilent = errors.New("the adapter doesn't answer")

// WrongPassword says that the password isn't the one on this adapter's label, or not any more.
type WrongPassword struct {
	Left int // tries until it stops listening, or 0 if it didn't say
}

func (e WrongPassword) Error() string { return "the adapter says that this isn't its password" }

// Install sets an adapter up through its own web page, as a person would do it: it logs in with the password from the
// label, puts our password there, hands in the settings and restarts the adapter. It is the way for an adapter that
// doesn't come to us by itself, and takes up to a minute or two. Afterwards the adapter reports to the Box.
//
// The maker doesn't describe this for others. These are the addresses its own web page uses, as two other projects have
// written them down for the V2, so a newer adapter may want something else.
func (s *Settings) Install(ctx context.Context, f Found, label string) error {
	at := f.Addr.Unmap()
	if !makers.MatchString(f.MAC) || !s.From.Contains(at) || !at.IsPrivate() && !at.IsLoopback() && !at.IsLinkLocalUnicast() {
		return errors.New("this is not an adapter on our network")
	}
	w := newWebPage(at, s.webPorts)
	password, err := s.enter(ctx, w, f.MAC, strings.TrimSpace(label))
	if err != nil {
		return err
	}
	// Only now it is ours: with a wrong password it may have been somebody else's.
	a, err := s.Store.adapter(f.MAC, 1, 0)
	if err != nil {
		return err
	}
	if password != a.Admin {
		// If the power fails from here on, one of the two passwords is right.
		if err := s.Store.give(a.MAC, at); err != nil {
			return err
		}
		// Until this is done, the adapter forgets all its settings when it restarts.
		if err := w.change(ctx, password, a.Admin); err != nil {
			return fmt.Errorf("our own password: %w", err)
		}
	}
	if err := s.Store.give(a.MAC, at); err != nil {
		return err
	}
	// Some forget who we are when something changes, so each of these may need another login.
	if err := w.again(ctx, a.Admin, func() error { return w.restore(ctx, s.file(a, false)) }); err != nil {
		return fmt.Errorf("its settings: %w", err)
	}
	err = w.again(ctx, a.Admin, func() error { return w.restart(ctx) })
	if err != nil && !errors.Is(err, ErrSilent) { // silence is what a restart sounds like
		return fmt.Errorf("restarting it: %w", err)
	}
	s.log().Info("adapter set up through its web page", "mac", a.MAC, "at", at)
	return nil
}

// enter logs in and gives the password that was right: the one on the label, or ours if we have been here before. Ours goes
// first then, but not again after the adapter has refused it, because it only takes a few wrong ones.
func (s *Settings) enter(ctx context.Context, w *webPage, mac, label string) (string, error) {
	old, _ := s.Store.get(mac)
	s.mu.Lock()
	refused := s.refused[mac]
	s.mu.Unlock()
	var wrong WrongPassword
	if old.Taken && !refused {
		err := w.login(ctx, old.Admin)
		if !errors.As(err, &wrong) {
			return old.Admin, err
		}
		s.mu.Lock()
		if s.refused == nil {
			s.refused = map[string]bool{}
		}
		s.refused[mac] = true
		s.mu.Unlock()
		if label == "" {
			return "", err
		}
	}
	err := w.login(ctx, label)
	if err == nil {
		s.mu.Lock()
		delete(s.refused, mac) // it gets ours next
		s.mu.Unlock()
	}
	return label, err
}

// webPage is an adapter's own web page.
type webPage struct {
	client  *http.Client
	base    []string // the ways to reach it. After the first answer it is only one
	session string
}

func newWebPage(at netip.Addr, ports [2]int) *webPage {
	host := func(port, usual int) string {
		if port == 0 || port == usual {
			return at.String()
		}
		return net.JoinHostPort(at.String(), strconv.Itoa(port))
	}
	jar, _ := cookiejar.New(nil)
	return &webPage{
		base: []string{"https://" + host(ports[0], 443), "http://" + host(ports[1], 80)},
		client: &http.Client{
			Jar:           jar,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport: &http.Transport{
				Proxy: nil, // it is in this house
				// Every adapter comes with a certificate it has made itself. Nobody can vouch for it, so there is nothing to
				// check. The way there stays inside the home network: Install takes no other address.
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
				DialContext:     (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			},
		},
	}
}

// answer is what the web page says to everything: "success" or "error", and details in all kinds of forms.
type answer struct {
	Response string          `json:"response"`
	Body     json.RawMessage `json:"body"`
}

// why gives the details of a refusal.
func (a answer) why() string {
	var t string
	if json.Unmarshal(a.Body, &t) == nil {
		return t
	}
	var o struct {
		Reason string `json:"reason"`
	}
	json.Unmarshal(a.Body, &o)
	return o.Reason
}

func (w *webPage) post(ctx context.Context, path, kind string, body []byte, wait time.Duration) (answer, error) {
	ctx, stop := context.WithTimeout(ctx, wait)
	defer stop()
	var last error
	for i, base := range w.base {
		q, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/cgi-bin/"+path, bytes.NewReader(body))
		if err != nil {
			return answer{}, err
		}
		q.Header.Set("Content-Type", kind)
		res, err := w.client.Do(q)
		if err != nil {
			if last = err; ctx.Err() == nil {
				continue // it may only know the other way
			}
			break
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if err != nil {
			return answer{}, err
		}
		w.base = w.base[i : i+1]
		var a answer
		if json.Unmarshal(b, &a) != nil || a.Response == "" {
			return answer{}, fmt.Errorf("an answer we don't understand (%d)", res.StatusCode)
		}
		var o struct {
			Token any `json:"session_token"`
		}
		if json.Unmarshal(a.Body, &o) == nil && o.Token != nil && o.Token != "" {
			w.session = fmt.Sprint(o.Token)
		}
		return a, nil
	}
	if ctx.Err() == context.Canceled {
		return answer{}, ctx.Err()
	}
	return answer{}, fmt.Errorf("%w: %w", ErrSilent, last)
}

func (w *webPage) form(ctx context.Context, path string, fields ...string) (answer, error) {
	v := url.Values{}
	for i := 0; i+1 < len(fields); i += 2 {
		v.Set(fields[i], fields[i+1])
	}
	if w.session != "" {
		v.Set("session_token", w.session)
	}
	return w.post(ctx, path, "application/x-www-form-urlencoded", []byte(v.Encode()), 10*time.Second)
}

func (w *webPage) login(ctx context.Context, password string) error {
	if password == "" {
		return WrongPassword{}
	}
	w.session = ""
	a, err := w.form(ctx, "dologin", "username", "admin", "P2", base64.StdEncoding.EncodeToString([]byte(password)))
	if err != nil {
		return err
	}
	if a.Response == "success" {
		if w.session == "" {
			return errors.New("the adapter let us in, but doesn't say how to go on")
		}
		return nil
	}
	why := strings.ToLower(a.why())
	if strings.Contains(why, "locked") {
		return ErrLocked
	}
	left := 0
	if n, ok := strings.CutPrefix(why, "remain"); ok {
		left, _ = strconv.Atoi(n)
	}
	return WrongPassword{Left: left}
}

func (w *webPage) change(ctx context.Context, from, to string) error {
	return agreed(w.form(ctx, "api-change_default_password", "user_name", "admin", "cur_pwd", from, "new_pwd", to))
}

// restore hands in the settings where the web page takes back a saved copy of them.
func (w *webPage) restore(ctx context.Context, settings []byte) error {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	f, err := m.CreateFormFile("cfg_file", "cfg.xml")
	if err != nil {
		return err
	}
	f.Write(settings)
	m.Close()
	return agreed(w.post(ctx, "restore_cfg?session_token="+url.QueryEscape(w.session), m.FormDataContentType(), b.Bytes(), time.Minute))
}

// again does something once more after a new login, unless there is no answer at all.
func (w *webPage) again(ctx context.Context, password string, do func() error) error {
	err := do()
	if err == nil || errors.Is(err, ErrSilent) || w.login(ctx, password) != nil {
		return err
	}
	return do()
}

func (w *webPage) restart(ctx context.Context) error { return agreed(w.form(ctx, "rs")) }

func agreed(a answer, err error) error {
	if err != nil {
		return err
	}
	if a.Response != "success" {
		return fmt.Errorf("the adapter said no: %.80q", a.why())
	}
	return nil
}
