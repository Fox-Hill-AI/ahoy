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
}

// Bridge connects telephones to one server.
type Bridge struct {
	cfg  Config
	api  *api
	keys *keys
	eng  *media.Engine
	done chan struct{}
}

// New prepares a bridge.
func New(ctx context.Context, cfg Config) (*Bridge, error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	b := &Bridge{cfg: cfg, done: make(chan struct{})}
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
	var desks sync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)
	err := p.Run(ctx, func(l line.Line) {
		d := &desk{b: b, line: l, log: b.cfg.Log.With("line", l.ID()), news: make(chan any, 256), played: map[string]bool{}}
		desks.Go(func() { d.run(ctx) })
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
