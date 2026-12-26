package ata

import (
	"errors"
	"fmt"
	"syscall"
)

// onlyOn keeps a socket on one network interface.
func onlyOn(name string) func(network, address string, c syscall.RawConn) error {
	return func(network, _ string, c syscall.RawConn) error {
		var err error
		e := c.Control(func(fd uintptr) {
			err = errors.Join(
				syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, name),
				syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1),
				syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_FREEBIND, 1))
		})
		if err := errors.Join(e, err); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
}

// early lets a socket take our address before the network port has it. The cable gets it only once something is
// plugged in.
func early(_, _ string, c syscall.RawConn) error {
	var err error
	e := c.Control(func(fd uintptr) { err = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_FREEBIND, 1) })
	return errors.Join(e, err)
}
