package line

import (
	"context"
	"sync"
)

// Providers looks for telephones in several places at once. When one place fails, all stop.
type Providers []Provider

// Run implements Provider.
func (p Providers) Run(ctx context.Context, found func(Line)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var all sync.WaitGroup
	errs := make(chan error, len(p))
	for _, x := range p {
		all.Go(func() {
			if err := x.Run(ctx, found); err != nil {
				errs <- err // the first one says what happened
				cancel()
			}
		})
	}
	all.Wait()
	select {
	case err := <-errs:
		return err
	default:
		return nil
	}
}
