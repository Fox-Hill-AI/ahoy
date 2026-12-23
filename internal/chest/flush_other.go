//go:build !unix

package chest

func flush(string) error { return nil }
