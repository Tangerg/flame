package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type exportFile struct {
	file            *os.File
	size            int
	destination     string
	selectedVersion os.FileInfo
	stagingPath     string
	stagedVersion   os.FileInfo
}

var errExportDestinationChanged = errors.New("export destination changed since it was selected")

func prepareExport(destination string, size int) (*exportFile, error) {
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
	return &exportFile{
		file: file, size: size, destination: destination,
		selectedVersion: selectedVersion, stagingPath: file.Name(),
	}, nil
}

func (f *exportFile) appendChunk(offset int, contents []byte) error {
	info, err := f.file.Stat()
	if err != nil {
		return err
	}
	if int64(offset) != info.Size() {
		return bridge.Reject(bridge.OffsetInvalid, errors.New("export offset does not match written bytes"))
	}
	if len(contents) > f.size-offset {
		return bridge.Reject(bridge.ChunkTooLarge, errors.New("export chunk exceeds remaining bytes"))
	}
	_, err = f.file.WriteAt(contents, info.Size())
	return err
}

func (f *exportFile) close() error {
	if f.file == nil {
		return nil
	}
	info, err := f.file.Stat()
	if err != nil {
		return err
	}
	file := f.file
	f.stagedVersion = info
	f.file = nil
	return file.Close()
}

func (f *exportFile) ownsStagingFile() bool { return f.stagingPath != "" }

// A path can change hands during a transfer. Only the file closed by
// this transfer may be published or removed.
func (f *exportFile) checkStagingPath() error {
	current, err := os.Lstat(f.stagingPath)
	if errors.Is(err, os.ErrNotExist) || err == nil && !os.SameFile(f.stagedVersion, current) {
		f.stagingPath = ""
		return nil
	}
	return err
}

func (f *exportFile) discard() error {
	if !f.ownsStagingFile() {
		return nil
	}
	closed := f.close()
	if f.stagedVersion == nil {
		return closed
	}
	if err := f.checkStagingPath(); err != nil || !f.ownsStagingFile() {
		return errors.Join(closed, err)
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
	if f.stagedVersion.Size() != int64(f.size) {
		return bridge.Reject(bridge.SizeMismatch, errors.New("export is incomplete"))
	}
	if err := f.checkStagingPath(); err != nil {
		return err
	}
	if !f.ownsStagingFile() {
		return errors.New("export staging file changed during transfer")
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
