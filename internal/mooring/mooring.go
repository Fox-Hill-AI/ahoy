// Package mooring is how the box is tied up: to the home network over Wi-Fi, and to the phone adapter with a cable.
//
// Changing networks needs more rights than Ahoy has, so a small program of its own does it on the memory card (see
// deploy/card/mooring). This package is what the two say to each other, over a socket that nobody outside the box can
// reach.
package mooring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"
	"unicode/utf8"
)

// Socket is where the other program listens.
const Socket = "/run/mooring/ask"

// Name is what the box's own Wi-Fi is called.
const Name = "Ahoy"

// Own is the box's address on its own Wi-Fi, and Phone the one on the adapter's cable.
//
// Own looks like an address on the internet, because some cell phones don't open the page of a Wi-Fi by themselves when it
// has an address like those at home. WLED does the same, for lamps in a great many homes. Nobody misses the real 4.3.2.1:
// there is no internet on our own Wi-Fi. And when the page doesn't open, this is easy to type.
var (
	Own   = netip.MustParsePrefix("4.3.2.1/24")
	Phone = netip.MustParsePrefix("10.77.0.1/24")
)

// Cable is what the box's network socket is good for.
type Cable string

// What can be on the other end.
const (
	Out     Cable = ""        // nothing is plugged in, or it has no power
	Looking Cable = "looking" // something is, and we find out what
	Adapter Cable = "adapter" // nobody gives out addresses there, so it's ours: for the phone adapter
	Router  Cable = "router"  // the home network
)

// Wifi is how the box's Wi-Fi is doing.
type Wifi string

// The states of the Wi-Fi.
const (
	None    Wifi = ""        // this computer has no Wi-Fi, or it doesn't work
	Idle    Wifi = "idle"    // the box knows no home network
	Open    Wifi = "open"    // the box's own Wi-Fi is there, for a cell phone to join
	Joining Wifi = "joining" // it tries a new home network
	On      Wifi = "on"      // it is in the home network
	Lost    Wifi = "lost"    // it can't reach the home network it knows, and keeps trying
)

// Why is the reason that the last try to join a home network failed.
type Why string

// The reasons.
const (
	Password Why = "password" // most likely it's the wrong one
	Away     Why = "away"     // no such network in reach
	Silent   Why = "silent"   // the network gave us no address
	Other    Why = "other"
)

// Network is a Wi-Fi network in reach.
type Network struct {
	Name   string `json:"name"`
	Bars   int    `json:"bars"`           // 1 to 4
	Locked bool   `json:"locked"`         // it has a password
	Hard   bool   `json:"hard,omitempty"` // it wants something that this box can't do: a name for each person, or only WPA3
}

// State is everything there is to know.
type State struct {
	Cable Cable         `json:"cable"`
	Wifi  Wifi          `json:"wifi"`
	Home  string        `json:"home,omitempty"`  // the home network that the box knows
	Tried string        `json:"tried,omitempty"` // the network of the last try, since the box was switched on
	Why   Why           `json:"why,omitempty"`   // the last try failed
	Tries int           `json:"tries,omitempty"` // how many there were
	Near  []Network     `json:"near,omitempty"`  // the strongest first, as they were before our own Wi-Fi opened
	Guest bool          `json:"guest,omitempty"` // a cell phone is on our own Wi-Fi
	Ends  time.Duration `json:"ends,omitempty"`  // our own Wi-Fi stays open that long, unless somebody asks for it again
}

// Harbor changes the box's networks.
type Harbor interface {
	State(ctx context.Context) (State, error)
	// Open opens the box's own Wi-Fi. While it's open the box can't be on the home Wi-Fi: it has only one radio. When the
	// box knows a home network, it goes back there after a while.
	Open(ctx context.Context) error
	// Join leaves our own Wi-Fi and tries a home network. If that fails, our own opens again, with the reason in State.
	// Only a network that worked is remembered.
	Join(ctx context.Context, name, password string) error
}

// ErrName and ErrPassword mean that no Wi-Fi network can have such a name or password.
var (
	ErrName     = errors.New("no network can have this name")
	ErrPassword = errors.New("no network can have this password")
)

// Check says whether there can be such a network. An empty password is for one without.
func Check(name, password string) error {
	// It is 32 bytes at most. But of a name that isn't in UTF-8 we only have the letters for people, which can take more.
	if name == "" || utf8.RuneCountInString(name) > 32 {
		return ErrName
	}
	if n := len(password); n != 0 && (n < 8 || n > 63) {
		return ErrPassword
	}
	for _, c := range []byte(password) {
		if c < 32 || c == 127 {
			return ErrPassword
		}
	}
	return nil
}

// Client asks the program that does the work.
type Client struct{ http http.Client }

// Dial makes a client for the socket at path. It doesn't look whether anybody is there.
func Dial(path string) *Client {
	return &Client{http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		MaxIdleConns: 1, IdleConnTimeout: time.Minute,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		},
	}}}
}

// State asks how things are.
func (c *Client) State(ctx context.Context) (s State, err error) {
	return s, c.do(ctx, http.MethodGet, "state", nil, &s)
}

// Open opens the box's own Wi-Fi.
func (c *Client) Open(ctx context.Context) error { return c.do(ctx, http.MethodPost, "open", nil, nil) }

type join struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// Join tries a home network.
func (c *Client) Join(ctx context.Context, name, password string) error {
	if err := Check(name, password); err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, "join", join{name, password}, nil)
}

func (c *Client) do(ctx context.Context, method, what string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, "http://mooring/"+what, body)
	if err != nil {
		return err
	}
	a, err := c.http.Do(q)
	if err != nil {
		return err
	}
	defer a.Body.Close()
	if a.StatusCode != http.StatusOK {
		why, _ := io.ReadAll(io.LimitReader(a.Body, 200))
		return fmt.Errorf("mooring: %s", bytes.TrimSpace(why))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(a.Body, 1<<20)).Decode(out)
}

// Handler answers a Client.
func Handler(h Harbor) http.Handler {
	mux := http.NewServeMux()
	fail := func(w http.ResponseWriter, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
		}
	}
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		s, err := h.State(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		_ = json.NewEncoder(w).Encode(s)
	})
	mux.HandleFunc("POST /open", func(w http.ResponseWriter, r *http.Request) { fail(w, h.Open(r.Context())) })
	mux.HandleFunc("POST /join", func(w http.ResponseWriter, r *http.Request) {
		var j join
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&j); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		if err := Check(j.Name, j.Password); err != nil {
			fail(w, err)
			return
		}
		fail(w, h.Join(r.Context(), j.Name, j.Password))
	})
	return mux
}
