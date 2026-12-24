//go:build !linux

package dhcp

import (
	"context"
	"errors"
	"net/netip"
)

// ErrGone is what Watch returns when the network port isn't there any more.
var ErrGone = errors.New("the network port has gone")

var errLinux = errors.New("looking at a network port needs Linux")

// Look works on Linux only.
func Look(context.Context, string) (netip.Addr, error) { return netip.Addr{}, errLinux }

// Watch works on Linux only.
func Watch(context.Context, string, func(alone bool, other netip.Addr)) error { return errLinux }
