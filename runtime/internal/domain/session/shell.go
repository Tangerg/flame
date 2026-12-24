package session

import (
	"errors"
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
	Version  string
	Stopping bool
	Next     int64
	ID       string
	Command  string

	Exit *ShellExit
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
	ShellID string
	Text    string
	Dropped bool
	// Fault is why the log ends early or why a process may remain. The page is
	// what the log holds either way.
	Fault      error
	Offset     int64
	NextOffset int64
	HasMore    bool
	Exit       *ShellExit
}
