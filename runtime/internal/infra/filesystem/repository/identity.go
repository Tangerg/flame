package repository

import (
	"crypto/sha256"
	"fmt"
	"os"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// Include the canonical address in the binding. A rename must never transfer
// the authority of a previous occupant to a different directory at that address.
func DirectoryID(canonical string) (string, error) {
	file, _, err := filesystem.OpenDirectory(canonical)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return OpenedDirectoryID(canonical, file)
}

func OpenedDirectoryID(canonical string, file *os.File) (string, error) {
	id, err := filesystem.FileID(file)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(canonical+"\x00"+id))), nil
}
