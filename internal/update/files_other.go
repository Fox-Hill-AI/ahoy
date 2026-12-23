//go:build !unix

package update

import "os"

func flush(string) error { return nil }

func free(string) (int64, bool) { return 0, false }

func own(string, os.FileInfo) error { return nil }
