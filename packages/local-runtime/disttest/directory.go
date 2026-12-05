package disttest

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TempDirectory gives companion sockets a short pathname and removes immutable
// installed plugin directories when their test ends.
func TempDirectory(t testing.TB) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "flame-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				return err
			}
			return os.Chmod(path, 0o700)
		}); err != nil {
			t.Error(err)
		}
		if err := os.RemoveAll(directory); err != nil {
			t.Error(err)
		}
	})
	return directory
}
