//go:build !linux

package ata

import (
	"context"
	"errors"
	"net/netip"
	"syscall"
)

var errLinux = errors.New("an adapter on its own cable needs Linux")

func onlyOn(string) func(network, address string, c syscall.RawConn) error {
	return func(string, string, syscall.RawConn) error { return errLinux }
}

func early(string, string, syscall.RawConn) error { return nil }

func guard(context.Context, string, func(bool, netip.Addr)) error { return errLinux }
