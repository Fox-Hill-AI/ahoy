package ata

import (
	"net"

	"golang.org/x/sys/unix"
)

// throughLoopback makes messages to a group stay on this computer, where the test listens.
func throughLoopback(c *net.UDPConn) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var e error
	err = raw.Control(func(fd uintptr) {
		e = unix.SetsockoptInet4Addr(int(fd), unix.IPPROTO_IP, unix.IP_MULTICAST_IF, [4]byte{127, 0, 0, 1})
	})
	if err != nil {
		return err
	}
	return e
}
