//go:build !darwin

package fileobservation

import (
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

func metadataWatchPath(path string, mode os.FileMode) string {
	if mode&os.ModeSymlink != 0 {
		return filepath.Dir(path)
	}
	return path
}

// An inotify hint can arrive under a different registered name for the same
// inode. The portable watcher does not report the complete registration set.
func registrationPath(fsnotify.Event) string { return "" }

func newPathObservation() (pathObservation, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return pathObservation{}, err
	}
	return pathObservation{registry: watcher, events: watcher.Events, errors: watcher.Errors}, nil
}
