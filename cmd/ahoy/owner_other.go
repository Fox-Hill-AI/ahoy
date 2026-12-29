//go:build !unix

package main

import "errors"

func giveTo(string, string) error { return nil }

func handOver(string, []string) error { return errors.New("this works on Linux only") }

func readable() {}
