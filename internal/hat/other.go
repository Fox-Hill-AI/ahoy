//go:build !linux

package hat

import (
	"context"
	"errors"
	"log/slog"
)

var errElsewhere = errors.New("this board only works on a Raspberry Pi")

func openCard(string, settings, *slog.Logger) (card, error) { return nil, errElsewhere }

func watchButton(context.Context, func(bool)) error { return errElsewhere }

func watchKeypads(*slog.Logger) func(context.Context, func(int), func(byte)) error {
	return func(ctx context.Context, _ func(int), _ func(byte)) error { return errElsewhere }
}

func openLights(*slog.Logger) func([3]color) error {
	return func([3]color) error { return errElsewhere }
}
