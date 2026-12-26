//go:build unix

package chest

import (
	"errors"
	"io/fs"
	"os"
)

// flush makes sure that new names in a folder survive a power cut.
func flush(dir string) error {
	d, err := os.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer d.Close() //nolint:errcheck // only read
	return d.Sync()
}
