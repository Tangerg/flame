package shell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

func openShellLog() (*os.File, string, error) {
	file, err := os.CreateTemp("", "flame-shell-*.log")
	if err != nil {
		return nil, "", err
	}
	// Unix keeps the open descriptor addressable after unlink. No command can
	// discover the log by pathname, and abrupt Runtime exit also reclaims it.
	// Windows retains the private 0600 file until the original owner closes it.
	if runtime.GOOS != "windows" {
		if err := os.Remove(file.Name()); err != nil {
			return nil, "", errors.Join(err, file.Close(), os.Remove(file.Name()))
		}
		return file, "", nil
	}
	return file, file.Name(), nil
}

func (s *Shell) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outputErr != nil {
		return 0, s.outputErr
	}
	if s.log == nil || s.logReleased {
		return 0, os.ErrClosed
	}
	requested := min(int64(len(p)), maxShellOutputBytes-s.logBytes)
	var allowed int64
	for {
		used := s.spoolBytes.Load()
		allowed = min(requested, maxRetainedOutputBytes-used)
		if s.spoolBytes.CompareAndSwap(used, used+allowed) {
			break
		}
	}
	n, err := s.log.WriteAt(p[:allowed], s.logBytes)
	s.logBytes += int64(n)
	s.spoolBytes.Add(int64(n) - allowed)
	if n > 0 {
		s.signalOutputLocked()
	}
	if int64(n) < allowed && err == nil {
		err = io.ErrShortWrite
	}
	switch {
	case err != nil:
		s.outputErr = fmt.Errorf("the command was stopped because its output could not be saved: %w", err)
	case requested < int64(len(p)):
		s.outputErr = fmt.Errorf("the command was stopped because it wrote more than %d MiB of output", maxShellOutputBytes>>20)
	case allowed < requested:
		s.outputErr = fmt.Errorf("the command was stopped because all saved command output reached %d MiB", maxRetainedOutputBytes>>20)
	default:
		return n, nil
	}
	s.cancel()
	return n, s.outputErr
}

func (s *Shell) signalOutputLocked() {
	if s.outputReady != nil {
		close(s.outputReady)
		s.outputReady = nil
	}
}

// OutputChanged wakes all observers on a write or exit. Subscribe before
// reading so a concurrent change is either in the page or signalled.
func (s *Shell) OutputChanged() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.outputChangedLocked()
}

func (s *Shell) outputChangedLocked() <-chan struct{} {
	if s.outputReady == nil {
		s.outputReady = make(chan struct{})
	}
	return s.outputReady
}

func (s *Shell) ReadOutput(offset int64) (session.ShellOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readOutputLocked(offset)
}

func (s *Shell) readOutputLocked(offset int64) (session.ShellOutput, error) {
	if offset < 0 || offset > s.logBytes {
		return session.ShellOutput{}, session.ErrShellOffset
	}
	if s.log == nil || s.logReleased {
		return session.ShellOutput{}, session.ErrShellNotFound
	}
	data := make([]byte, min(maxOutputPageBytes, s.logBytes-offset))
	if len(data) > 0 {
		if _, err := s.log.ReadAt(data, offset); err != nil {
			return session.ShellOutput{}, fmt.Errorf("shell: read saved output: %w", err)
		}
	}
	next := offset + int64(len(data))
	return session.ShellOutput{
		ShellID: s.id, Text: string(data), Dropped: s.outputErr != nil, Fault: errors.Join(s.outputErr, s.cleanup),
		Offset: offset, NextOffset: next, HasMore: next < s.logBytes, Exit: s.observedExit(),
	}, nil
}

func (s *Shell) releaseLog() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.logReleased {
		return nil
	}
	if s.log != nil {
		if err := s.log.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			return err
		}
		s.log = nil
	}
	if s.logPath != "" {
		if err := os.Remove(s.logPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		s.logPath = ""
	}
	s.spoolBytes.Add(-s.logBytes)
	s.logReleased = true
	return nil
}
