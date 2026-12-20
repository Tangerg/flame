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

func (s *exportTransfer) abort() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.discard()
}

func (s *exportTransfer) discard() error {
	var err error
	if s.current != nil && s.current.file != nil {
		err = s.current.file.discard()
		if s.current.file.ownsStagingFile() {
			return err
		}
	}
	s.current = nil
	return err
}

func (s *exportTransfer) begin(name string, size int, picker exportDestinationPicker) (string, error) {
	if err := bridge.ValidateFileName(name); err != nil {
		return "", bridge.Reject(bridge.InvalidArgs, err)
	}
	if size < 0 {
		return "", bridge.Reject(bridge.InvalidArgs, errors.New("export size cannot be negative"))
	}
	s.mu.Lock()
	if s.current != nil {
		s.mu.Unlock()
		return "", bridge.Reject(bridge.SaveBusy, errors.New("another file export is in progress"))
	}
	attempt := &exportAttempt{id: rand.Text()}
	s.current = attempt
	s.mu.Unlock()
	// Navigation can revoke the originating document while the native picker is open.
	destination, err := picker.ChooseFileDestination(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != attempt {
		return "", nil
	}
	if err != nil || destination == "" {
		s.current = nil
		return "", err
	}
	attempt.file, err = prepareExport(destination, size)
	if err != nil {
		s.current = nil
		return "", err
	}
	return attempt.id, nil
}

func (s *exportTransfer) stagedFile(id string) *exportFile {
	if s.current != nil && s.current.id == id {
		return s.current.file
	}
	return nil
}

func (s *exportTransfer) appendChunk(id string, offset int, encoded string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.stagedFile(id)
	if file == nil {
		return errUnownedExport
	}
	contents, err := bridge.DecodeExportChunk(encoded)
	if err == nil {
		err = file.appendChunk(offset, contents)
	}
	if err != nil {
		return errors.Join(err, s.discard())
	}
	return nil
}

func (s *exportTransfer) finish(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.stagedFile(id)
	if file == nil {
		return errUnownedExport
	}
	err := file.publish()
	return errors.Join(err, s.discard())
}

func (s *exportTransfer) cancel(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stagedFile(id) == nil {
		return errUnownedExport
	}
	return s.discard()
}
