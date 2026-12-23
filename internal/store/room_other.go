//go:build !unix

package store

func room(string) (int64, bool) { return 0, false }
