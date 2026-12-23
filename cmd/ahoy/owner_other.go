//go:build !unix

package main

func giveTo(string, string) error { return nil }
