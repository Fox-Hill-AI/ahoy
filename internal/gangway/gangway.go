// Package gangway is the way on board: the page a box shows on the home network, where a grown-up without any
// technical knowledge sets it up from a cell phone.
//
// It is only for the home network, and it never holds anything about calls or people. Everything of that kind lives
// behind the box's own secure address.
package gangway

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// State is everything the page shows. The page asks for it once a second.
type State struct {
	Version string `json:"version"`
	Here    string `json:"here"`            // our address in numbers, http://192.168.1.20
	Cable   string `json:"cable,omitempty"` // "adapter" when the adapter belongs into the box itself, and not into the router
	Wifi    string `json:"wifi,omitempty"`  // the Wi-Fi that the box is on

	Elsewhere bool `json:"elsewhere,omitempty"` // the family in here belongs to a server with an address of its own

	// The box itself is a telephone, see package hat.
	Board  bool   `json:"board,omitempty"`
	Plain  bool   `json:"plain,omitempty"`  // with whatever sound card the computer has, not with the board for the Raspberry Pi
	Button bool   `json:"button,omitempty"` // and it has a button all the same
	Broke  string `json:"broke,omitempty"`  // why its sound doesn't work
	Keypad bool   `json:"keypad,omitempty"` // it has one, to dial with

	// Telephones.
	Phones   []Phone  `json:"phones"`
	Waited   int      `json:"waited"`             // for this many seconds there was no telephone
	Moved    bool     `json:"moved,omitempty"`    // our address is a new one, so the adapter has to look for us again
	Wake     bool     `json:"wake,omitempty"`     // the box has just taken over from another one, so the adapter has to start again
	Adapters []string `json:"adapters,omitempty"` // seen on the network, by the end of the number on their label
	Install  string   `json:"install,omitempty"`  // "busy", "done", "wrong", "locked", "silent" or "failed"
	Left     int      `json:"left,omitempty"`     // tries, when the password was wrong

	// Where the family's Ahoy is: "" while nobody has said so, "here", or "there" on somebody else's server.
	Where  string `json:"where"`
	Server string `json:"server,omitempty"` // there

	// Our own address, see package outside.
	Step  string     `json:"step"`
	URL   string     `json:"url,omitempty"`
	Name  string     `json:"name,omitempty"`
	Why   string     `json:"why,omitempty"`
	Since int        `json:"since"` // seconds in this step
	Ends  *time.Time `json:"ends,omitempty"`
	Down  bool       `json:"down,omitempty"`

	Link string `json:"link,omitempty"` // opens Ahoy for the first captain
	Home bool   `json:"home"`           // there is a captain
	Lost string `json:"lost,omitempty"` // "sign-in" while a captain without a phone has to show who they are
	// Taken is true while somebody does that on another screen.
	Taken bool `json:"taken,omitempty"`

	Copied *time.Time `json:"copied,omitempty"` // when somebody last saved a copy of everything

	Wrecked bool `json:"wrecked,omitempty"` // the box can't read its card, and nothing else here means anything
}

// Phone is one telephone.
type Phone struct {
	Name  string `json:"name"`  // the end of the number on its adapter's label
	State string `json:"state"` // "gone", "quiet", "ringing", "up" or "used"
	Ours  bool   `json:"ours"`  // it belongs to somebody
}

// Box does what the page asks for.
type Box interface {
	State(r *http.Request) State
	Well() error                                       // nil when everything that should run does
	Trial() Trial                                      // of a new version, empty without one
	Ring()                                             // all new telephones
	Look(ctx context.Context) error                    // for adapters
	Install(adapter, password string) error            // starts to set one up
	Address() error                                    // starts to get one
	There(ctx context.Context, server string) error    // the family is on somebody else's server
	Renew() error                                      // the sign-in
	Lost(w http.ResponseWriter, r *http.Request) error // a captain has no phone any more
	Welcome() error                                    // one more adapter may come
	// Restore starts over with a copy of another box.
	Restore(ctx context.Context, password string, copied io.Reader) error
}

// Trial is what the keeper wants to know about a new version besides whether the box is well.
type Trial struct {
	Phone bool // somebody is on the phone, or was about to be: this is no moment to end
	Wait  bool // somebody has asked for the version from before, and it comes when nobody is on the phone
	// Lost is true when the box isn't well only because something from before the update is missing. That may have
	// another reason.
	Lost bool
}

// TrialHeader comes with the answer to /healthz while a new version is on trial.
const TrialHeader = "Ahoy-Trial"

func (t Trial) String() string {
	var all []string
	for _, x := range []struct {
		is   bool
		word string
	}{{t.Phone, "phone"}, {t.Wait, "wait"}, {t.Lost, "lost"}} {
		if x.is {
			all = append(all, x.word)
		}
	}
	return strings.Join(all, " ")
}

// ReadTrial is the way back from String. It skips what it doesn't know.
func ReadTrial(s string) (t Trial) {
	for _, w := range strings.Fields(s) {
		switch w {
		case "phone":
			t.Phone = true
		case "wait":
			t.Wait = true
		case "lost":
			t.Lost = true
		}
	}
	return t
}

// A copy may take a while on its way from a phone to the box. But when nothing comes for a minute, nothing will.
const patience, silence = 2 * time.Hour, time.Minute

// upload reads what a browser sends for as long as something comes.
type upload struct {
	io.ReadCloser
	c   *http.ResponseController
	end time.Time
}

func (u *upload) Read(b []byte) (int, error) {
	next := time.Now().Add(silence)
	if next.After(u.end) {
		next = u.end
	}
	_ = u.c.SetReadDeadline(next)
	return u.ReadCloser.Read(b)
}

// Sorry is an error for people. All others are only told to the log.
type Sorry string

func (s Sorry) Error() string { return string(s) }

//go:embed page
var files embed.FS

// Handler serves the page, with the styles, letters and pictures of the app. ours says whether a host in the address
// line is us: a page elsewhere could otherwise make a browser at home talk to the box under another name.
func Handler(b Box, app fs.FS, ours func(host string) bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(b.State(r))
	})
	// Whoever looks after the box asks this, above all when a new version is on trial: see deploy/card/keeper.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if t := b.Trial(); t != (Trial{}) {
			w.Header().Set(TrialHeader, t.String())
		}
		if err := b.Well(); err != nil {
			http.Error(w, "not well: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})
	do := func(path string, f func(w http.ResponseWriter, r *http.Request, in map[string]string) error) {
		mux.HandleFunc("POST /"+path, func(w http.ResponseWriter, r *http.Request) {
			in := map[string]string{}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
				http.Error(w, "Bad Request", http.StatusBadRequest)
				return
			}
			answer(w, f(w, r, in))
		})
	}
	do("ring", func(http.ResponseWriter, *http.Request, map[string]string) error { b.Ring(); return nil })
	do("look", func(_ http.ResponseWriter, r *http.Request, _ map[string]string) error { return b.Look(r.Context()) })
	do("install", func(_ http.ResponseWriter, _ *http.Request, in map[string]string) error {
		return b.Install(in["adapter"], in["password"])
	})
	do("address", func(http.ResponseWriter, *http.Request, map[string]string) error { return b.Address() })
	do("there", func(_ http.ResponseWriter, r *http.Request, in map[string]string) error {
		return b.There(r.Context(), in["server"])
	})
	do("renew", func(http.ResponseWriter, *http.Request, map[string]string) error { return b.Renew() })
	do("lost", func(w http.ResponseWriter, r *http.Request, _ map[string]string) error { return b.Lost(w, r) })
	do("welcome", func(http.ResponseWriter, *http.Request, map[string]string) error { return b.Welcome() })

	mux.HandleFunc("POST /restore", func(w http.ResponseWriter, r *http.Request) {
		r.Body = &upload{r.Body, http.NewResponseController(w), time.Now().Add(patience)}
		parts, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		word, err := parts.NextPart()
		if err != nil || word.FormName() != "password" {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		password, err := io.ReadAll(io.LimitReader(word, 1<<10))
		if err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		copied, err := parts.NextPart()
		if err != nil || copied.FormName() != "copy" {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		answer(w, b.Restore(r.Context(), string(password), copied))
	})

	mux.Handle("GET /", pages(app))
	safe := guard(http.NewCrossOriginProtection().Handler(mux))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ours(hostOf(r)) {
			http.Error(w, "Open http://"+Name+" instead.", http.StatusMisdirectedRequest)
			return
		}
		safe.ServeHTTP(w, r)
	})
}

// answer tells the page how it went.
func answer(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	say := ""
	if err != nil {
		say = "That didn’t work. Try again in a moment."
		if s := Sorry(""); errors.As(err, &s) {
			say = string(s)
		}
		w.WriteHeader(http.StatusConflict)
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"say": say})
}

// pages are our own files, and those of the app.
func pages(app fs.FS) http.Handler {
	page, err := fs.Sub(files, "page")
	if err != nil {
		panic(err) // the folder is built in
	}
	mine, theirs := http.FileServerFS(page), http.FileServerFS(app)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		from := theirs
		if p := strings.Trim(r.URL.Path, "/"); p == "" || p == "index.html" {
			from = mine
		} else if _, err := fs.Stat(page, p); err == nil {
			from = mine
		}
		from.ServeHTTP(w, r)
	})
}

// guard tells the browser that nobody else has any business with our pages.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// HomeOnly keeps out everybody who isn't on a network like the one at home. The page has no password, and a box that is
// plugged in somewhere else must not show it to the world.
func HomeOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, err := netip.ParseAddrPort(r.RemoteAddr)
		ip := from.Addr().Unmap()
		if err != nil || !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
