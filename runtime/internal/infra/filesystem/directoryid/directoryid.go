// Package directoryid names a directory so that another one in its place has
// another name.
package directoryid

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// Of names the directory at a canonical path. The path is part of the name: a
// rename must never carry the authority of a directory to another path.
func Of(canonical string) (string, error) { return of(canonical, filesystem.At(canonical)) }

// OfRoot names the directory that root has open. Looking its path up again could
// find another one.
func OfRoot(root *os.Root) (string, error) { return of(root.Name(), filesystem.In(root, ".")) }

func of(canonical string, location filesystem.Location) (_ string, err error) {
	directory, err := location.OpenDirectory()
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	id, err := directory.ID()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(canonical+"\x00"+id))), nil
}
