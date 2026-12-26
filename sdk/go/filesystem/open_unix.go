//go:build unix

package filesystem

import (
	"os"

	"golang.org/x/sys/unix"
)

// A FIFO that took the place of a file must not block its reader.
const readOnly = os.O_RDONLY | unix.O_NONBLOCK
