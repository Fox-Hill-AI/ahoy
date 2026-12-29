// Package bridge makes an old telephone an Ahoy phone. It lifts, dials, rings
// and talks like it always did, and it speaks where an app would show words.
// This is Ahoy's client without a screen.
package bridge

import (
	"cmp"
	"context"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"sync"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// Config of a bridge.
type Config struct {
	Server string // the address of the Ahoy server
	Dir    string // where the keys of the telephones are kept, except for a line.Keyed. Empty if there are no others
	Name   string // what a new telephone is called in the Helm
	// Label tells telephones apart when there are several: something a person finds
	// on the telephone or its adapter. May be nil.
	Label func(id string) string
	App   string // this program and its version
	Log   *slog.Logger
	Media media.Config
	// Show is told how things are whenever that changes, for a light on the box.
	// May be nil.
	Show func(Sign)
	// Tell gets every change at a telephone. It must not wait. May be nil.
	Tell func(Telephone)

	// The rest is for a box that runs the server in the same program.

	// Secret is what the server knows this box by. New telephones then wait in the
	// Helm by themselves, and nobody has to type numbers.
	Secret string
	// Inside is the server's Config.Inside, to speak for telephones that come from elsewhere.
	Inside string
	// Dial connects to the server, whatever its address says.
	Dial func(context.Context) (net.Conn, error)
	// ICE gives the ways to other phones, instead of what the server says, because
	// those are for phones elsewhere.
	ICE func(user string) []protocol.ICEServer
	// Welcome says where a grown-up sets up the box. It is nil when that is done.
	Welcome func() *Welcome
	// Wifi says how the box is doing with the home Wi-Fi. It is nil when somebody
	// else looks after that.
	Wifi func() Wifi
	// OpenWifi opens the box's own Wi-Fi, where a grown-up tells it another one.
	// Somebody at a telephone can ask for it as long as MayOpen says so. online is
	// whether that telephone reaches its server.
	OpenWifi func()
	MayOpen  func(online bool) bool
	// Ashore is the box's address on its own Wi-Fi.
	Ashore netip.Addr
}

// Wifi is how a box is doing with the home Wi-Fi, as far as people need to know.
type Wifi string

// What there is to say. When all is well, or a cable does the work, it's nothing.
const (
	WifiWait     Wifi = "wait"     // the box is busy with it
	WifiJoin     Wifi = "join"     // its own Wi-Fi is open, for a grown-up to go on
	WifiPassword Wifi = "password" // and this time the password was wrong
	WifiAway     Wifi = "away"     // and that Wi-Fi isn't here
	WifiNo       Wifi = "no"       // and something else was the matter
	WifiOn       Wifi = "on"       // it has just worked
	WifiLost     Wifi = "lost"     // the Wi-Fi that the box knows is out of reach
)

// Welcome is what a new box says into the first handset that is lifted.
type Welcome struct {
	Named bool       // http://ahoy.local works
	Addr  netip.Addr // the same in numbers
}

// Telephone is how one telephone is doing, for the page that sets up a box.
type Telephone struct {
	ID   string
	Sign Sign
	Here bool // plugged in, as far as we can tell
	Up   bool // the handset is up
	Keys bool // somebody can dial numbers on it, also 911
	Used bool // somebody has lifted it since the box was switched on
	Ours bool // it belongs to somebody in the home
}

// Sign is what a box with one light can say.
type Sign int

// The signs, from the least to the most important.
const (
	Ready    Sign = iota + 1 // calls work
	Starting                 // looking for a telephone or the server, or waiting to be added to a home
	Trouble                  // a telephone that was here is gone
	Ringing                  // somebody calls
)

// Bridge connects telephones to one server.
type Bridge struct {
	cfg  Config
	api  *api
	keys *keys
	eng  *media.Engine
	done chan struct{}

	mu     sync.Mutex
	phones map[string]Telephone
	desks  map[string]*desk
	shown  Sign
}

// New prepares a bridge.
func New(ctx context.Context, cfg Config) (*Bridge, error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	b := &Bridge{cfg: cfg, done: make(chan struct{}), phones: map[string]Telephone{}, desks: map[string]*desk{}}
	var err error
	if b.api, err = newAPI(ctx, cfg); err != nil {
		return nil, err
	}
	if b.keys, err = openKeys(cfg.Dir, cfg.Log); err != nil {
		return nil, err
	}
	b.eng, err = media.NewEngine(cfg.Media)
	return b, err
}

// Run looks after every telephone that p finds, until ctx ends.
func (b *Bridge) Run(ctx context.Context, p line.Provider) error {
	b.show()
	var desks sync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)
	err := p.Run(ctx, func(l line.Line) {
		d := &desk{b: b, api: b.api.as(l), line: l, log: b.cfg.Log.With("line", l.ID()), news: make(chan any, 256), played: map[string]bool{}}
		b.mu.Lock()
		b.desks[l.ID()] = d
		b.mu.Unlock()
		desks.Go(func() { d.run(ctx); b.left(d) })
	})
	cancel()
	close(b.done)
	desks.Wait()
	if ctx.Err() != nil && err == context.Canceled { //nolint:errorlint // the provider's plain way to say it was told to stop
		err = nil
	}
	_ = b.eng.Close()
	return err
}

// note remembers how one telephone is doing.
func (b *Bridge) note(t Telephone) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t.Used = t.Up || b.phones[t.ID].Used
	if b.phones[t.ID] != t {
		b.phones[t.ID] = t
		b.show()
		if b.cfg.Tell != nil {
			b.cfg.Tell(t)
		}
	}
}

func (b *Bridge) left(d *desk) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if id := d.line.ID(); b.desks[id] == d {
		delete(b.desks, id)
		delete(b.phones, id)
		b.show()
	}
}

// show shows what matters most of all telephones. Hold b.mu once Run has begun.
func (b *Bridge) show() {
	most := Sign(0)
	for _, t := range b.phones {
		most = max(most, t.Sign)
	}
	if most == 0 {
		most = Starting
	}
	if most != b.shown && b.cfg.Show != nil {
		b.shown = most
		b.cfg.Show(most)
	}
}

// Telephones says how every telephone is doing.
func (b *Bridge) Telephones() []Telephone {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Telephone, 0, len(b.phones))
	for _, t := range b.phones {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b Telephone) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// name is what a telephone is called in the Helm.
func (b *Bridge) name(id string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cfg.Label == nil || len(b.desks) < 2 {
		return b.cfg.Name
	}
	return b.cfg.Name + " " + b.cfg.Label(id)
}

// Hello rings every telephone that is new here, so that somebody lifts one and
// hears where to go on. Whoever is listening already hears it at once. When there
// is something to say about the Wi-Fi, all telephones ring.
func (b *Bridge) Hello() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, d := range b.desks {
		select {
		case d.news <- sayHello{}:
		default:
		}
	}
}
