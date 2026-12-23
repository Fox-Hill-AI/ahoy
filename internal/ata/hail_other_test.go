//go:build !linux

package ata

import (
	"errors"
	"net"
)

func throughLoopback(*net.UDPConn) error { return errors.New("only tried on Linux") }
