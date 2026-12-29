package main

import (
	"crypto/rand"
	"errors"
	"sync"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

type exportDestinationPicker interface{ ChooseFileDestination(string) (string, error) }

type exportTransfer struct {
	mu      sync.Mutex
	current *exportAttempt
}

type exportAttempt struct {
	id   string
	file *exportFile
}

var errUnownedExport = bridge.Reject(bridge.SaveMissing, errors.New("export does not belong to this transfer"))

func (t *exportTransfer) abort() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.discardLocked()
}

func (t *exportTransfer) discardLocked() error {
	var err error
	if t.current != nil && t.current.file != nil {
		err = t.current.file.discard()
		if t.current.file.ownsStagingFile() {
			return err
		}
	}
	t.current = nil
	return err
}

func (t *exportTransfer) begin(name string, size int, picker exportDestinationPicker) (string, error) {
	if err := bridge.ValidateFileName(name); err != nil {
		return "", bridge.Reject(bridge.InvalidArgs, err)
	}
	if size < 0 {
		return "", bridge.Reject(bridge.InvalidArgs, errors.New("export size cannot be negative"))
	}
	t.mu.Lock()
	if t.current != nil {
		t.mu.Unlock()
		return "", bridge.Reject(bridge.SaveBusy, errors.New("another file export is in progress"))
	}
	attempt := &exportAttempt{id: rand.Text()}
	t.current = attempt
	t.mu.Unlock()
	// Navigation can revoke the originating document while the native picker is open.
	destination, err := picker.ChooseFileDestination(name)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.current != attempt {
		return "", nil
	}
	if err != nil || destination == "" {
		t.current = nil
		return "", err
	}
	attempt.file, err = prepareExport(destination, size)
	if err != nil {
		t.current = nil
		return "", err
	}
	return attempt.id, nil
}

func (t *exportTransfer) stagedFileLocked(id string) *exportFile {
	if t.current != nil && t.current.id == id {
		return t.current.file
	}
	return nil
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
