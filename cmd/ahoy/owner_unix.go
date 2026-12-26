//go:build unix

package main

import (
	"os"
	"syscall"
)

// giveTo makes a file belong to whoever owns dir.
func giveTo(file, dir string) error {
	i, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if s, ok := i.Sys().(*syscall.Stat_t); ok {
		return os.Lchown(file, int(s.Uid), int(s.Gid))
	}
	return nil
}
