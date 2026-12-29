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

// handOver goes on as another program.
func handOver(path string, args []string) error { return syscall.Exec(path, args, os.Environ()) }

// readable lets others read what we write from now on, whatever systemd has set for us and for the box alike. The box runs as
// another user, and it has to start the program and to read the keeper's notes.
func readable() { syscall.Umask(0o022) }
