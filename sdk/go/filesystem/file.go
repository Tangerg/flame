// Package filesystem reads files of which another program can change the content
// or the name at any time.
package filesystem

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/capture"
)

var (
	ErrNotRegular   = errors.New("file input: source is not a regular file")
	ErrNotDirectory = errors.New("file input: source is not a directory")
	ErrFileTooLarge = errors.New("file input: source exceeds its byte limit")
	ErrChanged      = errors.New("file input: source changed")
)

type FileSizeLimitError struct {
	Size  int64
	Limit int64
}

func (s FileSizeLimitError) Error() string {
	return fmt.Sprintf("file input: source uses %d bytes; limit is %d", s.Size, s.Limit)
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

// CopyTo writes the complete content of the version that was opened.
func (f *File) CopyTo(ctx context.Context, destination io.Writer) error {
	// Some systems report no size for a file that has content.
	size, err := io.Copy(destination, io.LimitReader(capture.NewReader(ctx, f), min(f.limit, AnySize-1)+1))
	if err := errors.Join(err, f.Verify()); err != nil {
		return err
	}
	if size > f.limit {
		return FileSizeLimitError{Size: size, Limit: f.limit}
	}
	return nil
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
