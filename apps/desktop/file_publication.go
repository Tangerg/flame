package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
)

type exportFile struct {
	file            *os.File
	destination     string
	selectedVersion os.FileInfo
	stagingPath     string
}

var errExportDestinationChanged = errors.New("export destination changed since it was selected")

func prepareExport(destination string) (*exportFile, error) {
	selectedVersion, err := os.Lstat(destination)
	switch {
	case err == nil && !selectedVersion.Mode().IsRegular():
		return nil, errors.New("export destination is not a regular file")
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	file, err := os.CreateTemp(filepath.Dir(destination), ".flame-export-*")
	if err != nil {
		return nil, err
	}
	return &exportFile{file: file, destination: destination, selectedVersion: selectedVersion, stagingPath: file.Name()}, nil
}

func (f *exportFile) Write(contents []byte) (int, error) {
	if f.file == nil {
		return 0, os.ErrClosed
	}
	return f.file.Write(contents)
}

func (f *exportFile) position() (int64, error) {
	if f.file == nil {
		return 0, os.ErrClosed
	}
	return f.file.Seek(0, io.SeekCurrent)
}

func (f *exportFile) close() error {
	if f.file == nil {
		return nil
	}
	file := f.file
	f.file = nil
	return file.Close()
}

func (f *exportFile) ownsStagingFile() bool { return f.stagingPath != "" }

func (f *exportFile) discard() error {
	closed := f.close()
	if !f.ownsStagingFile() {
		return closed
	}
	removed := os.Remove(f.stagingPath)
	if removed == nil || errors.Is(removed, os.ErrNotExist) {
		f.stagingPath = ""
		removed = nil
	}
	return errors.Join(closed, removed)
}

func (f *exportFile) publish() error {
	if f.file == nil {
		return os.ErrClosed
	}
	mode := filesystem.PrivateFileMode
	if f.selectedVersion != nil {
		mode = f.selectedVersion.Mode().Perm()
	}
	if err := f.file.Chmod(mode); err != nil {
		return err
	}
	if err := errors.Join(f.file.Sync(), f.close()); err != nil {
		return err
	}
	if err := f.publishStagedFile(); err != nil {
		return fmt.Errorf("publish export: %w", err)
	}
	return nil
}

func (f *exportFile) publishStagedFile() error {
	if f.selectedVersion == nil {
		err := f.publishNew()
		if errors.Is(err, os.ErrExist) {
			return errExportDestinationChanged
		}
		return err
	}
	current, err := os.Lstat(f.destination)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return errExportDestinationChanged
	case err != nil:
		return err
	case !filesystem.SameVersion(f.selectedVersion, current):
		return errExportDestinationChanged
	}
	if err := os.Rename(f.stagingPath, f.destination); err != nil {
		return err
	}
	f.stagingPath = ""
	return nil
}
