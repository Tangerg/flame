// Package localfile answers for the files and folders that the user named.
package localfile

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/dustin/go-humanize"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// Read returns the content of one version of the regular file at a resolved
// path. A link that took its place in the meantime is not followed.
func Read(ctx context.Context, path string, maximumBytes int64) (_ []byte, err error) {
	source, err := os.Lstat(path)
	if err != nil {
		return nil, Unusable(err)
	}
	file, opened, err := filesystem.OpenFileExpected(path, source, maximumBytes)
	if err != nil {
		return nil, Unusable(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	content, err := io.ReadAll(io.LimitReader(cancelableReader{ctx, file}, maximumBytes+1))
	if err == nil {
		err = filesystem.VerifyPathVersion(file, opened, path)
	}
	if err != nil {
		return nil, Unusable(err)
	}
	return content, nil
}

type cancelableReader struct {
	context.Context
	io.Reader
}

func (r cancelableReader) Read(buffer []byte) (int, error) {
	if err := context.Cause(r.Context); err != nil {
		return 0, err
	}
	return r.Reader.Read(buffer)
}

// Unusable says why a file or folder cannot be used. Whoever reports it names it
// the way the user did.
func Unusable(err error) error {
	if limit, ok := errors.AsType[filesystem.FileSizeLimitError](err); ok {
		return errors.New("it is larger than " + humanize.IBytes(uint64(limit.Limit)))
	}
	switch {
	case errors.Is(err, filesystem.ErrNotRegular):
		return errors.New("it is not a regular file")
	case errors.Is(err, filesystem.ErrNotDirectory):
		return errors.New("it is not a folder")
	case errors.Is(err, filesystem.ErrChanged):
		return errors.New("it changed while it was being read, try again")
	}
	for {
		located, ok := errors.AsType[*fs.PathError](err)
		if !ok {
			return err
		}
		err = located.Err
	}
}

// ExpandHome reads a leading ~ the way a shell does.
func ExpandHome(path string) (string, error) {
	rest, ok := strings.CutPrefix(path, "~")
	if !ok || rest != "" && rest[0] != '/' {
		return path, nil
	}
	home, err := os.UserHomeDir()
	return home + rest, err
}
