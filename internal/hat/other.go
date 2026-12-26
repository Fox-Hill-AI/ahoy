//go:build !linux

package hat

import (
	"context"
	"errors"
	"log/slog"
)

var errElsewhere = errors.New("a computer can only be a telephone by itself with Linux. Anywhere else, use Ahoy in the browser")

const boardButton = 17

// Cards are the sound cards of this computer.
func Cards() ([]Card, error) { return nil, errElsewhere }

// Keypads are the names of those that are plugged in.
func Keypads() ([]string, error) { return nil, errElsewhere }

func find(Config) (place, error) { return place{}, errElsewhere }

func openCard(Config, settings) (card, error) { return nil, errElsewhere }

func watchButton(context.Context, int, func(bool)) error { return errElsewhere }

func watchKeypads(*slog.Logger) func(context.Context, func(int), func(byte)) error {
	return func(ctx context.Context, _ func(int), _ func(byte)) error { return errElsewhere }
}

func openLights(*slog.Logger) func([3]color) error {
	return func([3]color) error { return errElsewhere }
}
