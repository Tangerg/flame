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

func NewPathWatcher() (PathWatcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return PathWatcher{}, err
	}
	return PathWatcher{registry: watcher, Events: watcher.Events, Errors: watcher.Errors}, nil
}
