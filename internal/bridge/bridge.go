// Package bridge makes an old telephone an Ahoy phone. It lifts, dials, rings
// and talks like it always did, and it speaks where an app would show words.
// This is Ahoy's client without a screen.
package bridge

import (
	"context"
	"log/slog"
	"sync"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// Config of a bridge.
type Config struct {
	Server string // the address of the Ahoy server
	Dir    string // where the keys of the telephones are kept
	Name   string // what a new telephone is called in the Helm
	App    string // this program and its version
	Log    *slog.Logger
	Media  media.Config
	// Show is told how things are whenever that changes, for a light on the box.
	// May be nil.
	Show func(Sign)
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

	mu    sync.Mutex
	signs map[string]Sign // by telephone
	shown Sign
}

// New prepares a bridge.
func New(ctx context.Context, cfg Config) (*Bridge, error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	b := &Bridge{cfg: cfg, done: make(chan struct{}), signs: map[string]Sign{}}
	var err error
	if b.api, err = newAPI(ctx, cfg.Server); err != nil {
		return nil, err
	}
	if b.keys, err = openKeys(cfg.Dir); err != nil {
		return nil, err
	}
	b.eng, err = media.NewEngine(cfg.Media)
	return b, err
}

// Run looks after every telephone that p finds, until ctx ends.
func (b *Bridge) Run(ctx context.Context, p line.Provider) error {
	b.sign("", 0)
	var desks sync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)
	err := p.Run(ctx, func(l line.Line) {
		d := &desk{b: b, line: l, log: b.cfg.Log.With("line", l.ID()), news: make(chan any, 256), played: map[string]bool{}}
		desks.Go(func() { d.run(ctx); b.sign(l.ID(), 0) })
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

// sign remembers how one telephone is doing, 0 for gone, and shows what matters
// most of all of them.
func (b *Bridge) sign(id string, s Sign) {
	if b.cfg.Show == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.signs[id] == s && b.shown != 0 {
		return
	}
	if delete(b.signs, id); s != 0 {
		b.signs[id] = s
	}
	most := Sign(0)
	for _, s := range b.signs {
		most = max(most, s)
	}
	if most == 0 {
		most = Starting
	}
	if most != b.shown {
		b.shown = most
		b.cfg.Show(most)
	}
}
