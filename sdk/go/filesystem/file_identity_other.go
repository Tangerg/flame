//go:build !unix && !windows

package filesystem

import (
	"errors"
	"os"
)

func fileIdentity(*os.File) (device, inode uint64, err error) {
	return 0, 0, errors.New("filesystem: stable file identity is unsupported on this platform")
}
