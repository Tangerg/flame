// Package filesystem reads files of which another program can change the content
// or the name at any time.
package filesystem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/capture"
)

var (
	ErrNotRegular   = errors.New("filesystem: not a regular file")
	ErrNotDirectory = errors.New("filesystem: not a directory")
	ErrFileTooLarge = errors.New("filesystem: the file is too large")
	ErrChanged      = errors.New("filesystem: the file changed")
)

type FileSizeLimitError struct {
	Size  int64
	Limit int64
}

func (s FileSizeLimitError) Error() string {
	return fmt.Sprintf("filesystem: the file has %d bytes, the limit is %d", s.Size, s.Limit)
}

func (s FileSizeLimitError) Unwrap() error { return ErrFileTooLarge }

// File is the version of a file or directory that was at a location when it was
// opened. What was read from it is of that version only once Verify succeeds.
type File struct {
	*os.File
	info     os.FileInfo
	location Location
	limit    int64
}

// Info describes the version that was opened.
func (f *File) Info() os.FileInfo { return f.info }

// HasExecutableMode checks the file mode only. The host decides whether the
// current user can launch the program.
func (f *File) HasExecutableMode() bool {
	mode := f.info.Mode()
	return mode.IsRegular() && (runtime.GOOS == "windows" || mode&ExecutableBits != 0)
}

// ID names the opened object independently of where it is.
func (f *File) ID() (string, error) {
	device, inode, err := fileIdentity(f.File)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x:%x", device, inode), nil
}

// Verify fails with [ErrChanged] once the file was written to or something else
// is at its location.
func (f *File) Verify() error {
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	current, err := f.location.Stat()
	if err != nil {
		return lost(err)
	}
	if !SameVersion(f.info, opened) || !SameVersion(opened, current) {
		return ErrChanged
	}
	return nil
}

// CopyTo writes the complete opened version without moving the file offset.
func (f *File) CopyTo(ctx context.Context, destination io.Writer) error {
	// Some files report zero size despite having content. Use the reported
	// size only to avoid io.Copy's full buffer for small files.
	source := io.NewSectionReader(f, 0, min(f.limit, AnySize-1)+1)
	var buffer []byte
	if _, direct := destination.(io.ReaderFrom); !direct && f.info.Size() < 32<<10 {
		buffer = make([]byte, max(bytes.MinRead, f.info.Size()))
	}
	size, err := io.CopyBuffer(destination, capture.NewReader(ctx, source), buffer)
	if err := errors.Join(err, f.Verify()); err != nil {
		return err
	}
	if size > f.limit {
		return FileSizeLimitError{Size: size, Limit: f.limit}
	}
	return nil
}

// SHA256 returns the digest of the complete opened version.
func (f *File) SHA256(ctx context.Context) ([sha256.Size]byte, error) {
	hash := sha256.New()
	if err := f.CopyTo(ctx, hash); err != nil {
		return [sha256.Size]byte{}, err
	}
	return [sha256.Size]byte(hash.Sum(nil)), nil
}

// ReadAll returns what CopyTo writes.
func (f *File) ReadAll(ctx context.Context) ([]byte, error) {
	content := bytes.NewBuffer(make([]byte, 0, f.info.Size()+bytes.MinRead))
	if err := f.CopyTo(ctx, content); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

// List returns at most limit entries of the directory ordered by name, and
// whether it has more.
func (f *File) List(limit int) (_ []os.DirEntry, more bool, _ error) {
	entries, err := f.ReadDir(limit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	more = len(entries) > limit
	entries = entries[:min(len(entries), limit)]
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, more, nil
}

// SameVersion is stricter than [os.SameFile] because content readers also depend
// on size, mode and modification time.
func SameVersion(left, right os.FileInfo) bool {
	return left != nil && right != nil &&
		os.SameFile(left, right) &&
		left.Size() == right.Size() &&
		left.Mode() == right.Mode() &&
		left.ModTime().Equal(right.ModTime())
}
