//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !windows

package main

import (
	"errors"
	"os"
)

func acquireVersionListLock(*os.File) (func() error, error) {
	return nil, errors.New("version list locking is unavailable on this platform")
}
