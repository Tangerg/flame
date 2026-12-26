//go:build !unix

package filesystem

import "os"

const readOnly = os.O_RDONLY
