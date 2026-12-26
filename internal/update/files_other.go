//go:build !unix

package update

import "os"

func flush(string) error { return nil }

func free(string) (int64, bool) { return 0, false }

func own(*os.File, os.FileInfo) error { return nil }

func lock(string) (func(), error) { return func() {}, nil }
