package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

type exportDestinationPicker interface{ ChooseFileDestination(string) (string, error) }

type exportTransfer struct {
	mu sync.Mutex
	id string
	// Revocation is immediate. Cleanup can outlive the handle that owned the file.
	staged *exportFile
}

var errUnownedExport = bridge.Reject(bridge.SaveMissing, errors.New("export does not belong to this transfer"))

func (t *exportTransfer) abort() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.discardLocked()
}

func (t *exportTransfer) discardLocked() error {
	t.id = ""
	if t.staged == nil {
		return nil
	}
	err := t.staged.discard()
	if !t.staged.ownsStagingFile() {
		t.staged = nil
	}
	return err
}

func (t *exportTransfer) reserve() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.id != "" {
		return "", bridge.Reject(bridge.SaveBusy, errors.New("another file export is in progress"))
	}
	if err := t.discardLocked(); err != nil {
		return "", fmt.Errorf("discard previous export: %w", err)
	}
	t.id = rand.Text()
	return t.id, nil
}

func (t *exportTransfer) begin(name string, size int, picker exportDestinationPicker) (string, error) {
	if err := bridge.ValidateFileName(name); err != nil {
		return "", bridge.Reject(bridge.InvalidArgs, err)
	}
	if size < 0 {
		return "", bridge.Reject(bridge.InvalidArgs, errors.New("export size cannot be negative"))
	}
	id, err := t.reserve()
	if err != nil {
		return "", err
	}
	// Navigation can revoke the originating document while the native picker is open.
	destination, err := picker.ChooseFileDestination(name)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.id != id {
		return "", nil
	}
	if err == nil && destination != "" {
		t.staged, err = prepareExport(destination, size)
	}
	if t.staged == nil {
		t.id = ""
	}
	return t.id, err
}

func (t *exportTransfer) stagedFileLocked(id string) *exportFile {
	if id == "" || id != t.id {
		return nil
	}
	return t.staged
}

func (t *exportTransfer) appendChunk(id string, offset int, encoded string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	file := t.stagedFileLocked(id)
	if file == nil {
		return errUnownedExport
	}
	contents, err := bridge.DecodeExportChunk(encoded)
	if err == nil {
		err = file.appendChunk(offset, contents)
	}
	if err != nil {
		return errors.Join(err, t.discardLocked())
	}
	return nil
}

func (t *exportTransfer) finish(id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	file := t.stagedFileLocked(id)
	if file == nil {
		return errUnownedExport
	}
	err := file.publish()
	return errors.Join(err, t.discardLocked())
}

func (t *exportTransfer) cancel(id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stagedFileLocked(id) == nil {
		return errUnownedExport
	}
	return t.discardLocked()
}
