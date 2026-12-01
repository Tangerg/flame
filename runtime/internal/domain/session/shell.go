package session

import (
	"errors"
	"time"
)

var (
	ErrShellNotFound = errors.New("shell not found in session")
	ErrShellRunning  = errors.New("shell is still running")
	ErrShellOffset   = errors.New("offset is outside retained shell output")
)

type Shell struct {
	ID        string
	Command   string
	Directory string
	StartedAt time.Time
	Exit      *ShellExit
}

type ShellExit struct {
	Info     string
	Code     int
	Killed   bool
	Duration time.Duration
}

type ShellOutput struct {
	ShellID    string
	Text       string
	Dropped    bool
	Offset     int64
	NextOffset int64
	HasMore    bool
	Exit       *ShellExit
}
