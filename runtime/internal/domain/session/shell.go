package session

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"time"
)

var (
	ErrShellNotFound = errors.New("shell not found in session")
	ErrShellChanged  = errors.New("shell version changed")
	ErrShellRunning  = errors.New("shell is still running")
	ErrShellOffset   = errors.New("offset is outside retained shell output")
)

type ShellOrigin struct {
	SessionID, RunID, ItemID, Title string
}

type Shell struct {
	ShellOrigin
	ID       string
	Command  string
	Stopping bool
	Next     int64
	Exit     *ShellExit
}

func (s Shell) Version() string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s:%d:%t:%t", s.ID, s.Next, s.Stopping, s.Exit != nil)))
}

type ShellExit struct {
	EndedAt  time.Time
	Signal   string
	Info     string
	Code     int
	Killed   bool
	Duration time.Duration
}

type ShellOutput struct {
	Shell   Shell
	Offset  int64
	Bytes   []byte
	Dropped bool
	// Fault is why the log ends early or why a process may remain. The page is
	// what the log holds either way.
	Fault error
}

func (p ShellOutput) NextOffset() int64 { return p.Offset + int64(len(p.Bytes)) }

func (p ShellOutput) HasMore() bool { return p.NextOffset() < p.Shell.Next }
