package protocol

import "time"

//flame:enum
type ShellState string

const (
	ShellRunning  ShellState = "running"
	ShellStopping ShellState = "stopping"
	ShellExited   ShellState = "exited"
	ShellLost     ShellState = "lost"
	ShellReleased ShellState = "released"
)

//flame:enum
type ShellChannel string

const (
	ShellStdout   ShellChannel = "stdout"
	ShellStderr   ShellChannel = "stderr"
	ShellCombined ShellChannel = "combined"
)

type ShellKey struct {
	SessionID string `json:"sessionId"`
	ShellID   string `json:"shellId"`
}
type WatchShellRequest struct {
	ShellKey
	Offset string `json:"offset,omitempty"`
}
type StopShellRequest struct {
	ShellKey
	Reason string `json:"reason,omitempty"`
}
type ReleaseShellRequest struct {
	ShellKey
	Version string `json:"version"`
}
type ListShellsRequest struct {
	PageQuery
	SessionID string     `json:"sessionId"`
	ShellID   string     `json:"shellId,omitempty"`
	RunID     string     `json:"runId,omitempty"`
	State     ShellState `json:"state,omitzero"`
}
type Shell struct {
	ID        string     `json:"id"`
	Version   string     `json:"version"`
	SessionID string     `json:"sessionId"`
	RunID     string     `json:"runId"`
	ItemID    string     `json:"itemId"`
	Title     string     `json:"title"`
	State     ShellState `json:"state"`
	First     string     `json:"first"`
	Next      string     `json:"next"`
	ExitCode  *int       `json:"exitCode,omitzero"`
	Signal    string     `json:"signal,omitempty"`
	EndedAt   *time.Time `json:"endedAt,omitzero"`
}
type ShellStart struct {
	Shell Shell  `json:"shell"`
	From  string `json:"from"`
}
type ShellData struct {
	ShellID string       `json:"shellId"`
	Offset  string       `json:"offset"`
	Next    string       `json:"next"`
	Channel ShellChannel `json:"channel"`
	Bytes   []byte       `json:"bytes"`
	HasMore bool         `json:"hasMore"`
}
type ShellExit struct {
	ShellID  string       `json:"shellId"`
	Next     string       `json:"next"`
	State    ShellState   `json:"state"`
	ExitCode *int         `json:"exitCode,omitzero"`
	Signal   string       `json:"signal,omitempty"`
	EndedAt  time.Time    `json:"endedAt"`
	Problem  *FailureData `json:"problem,omitzero"`
}
type ShellGap struct {
	Requested string `json:"requested"`
	First     string `json:"first"`
	Next      string `json:"next"`
}

// ShellEvent carries exactly one notification from a shell subscription.
type ShellEvent struct {
	Data *ShellData `json:"data,omitzero"`
	Exit *ShellExit `json:"exit,omitzero"`
	Gap  *ShellGap  `json:"gap,omitzero"`
}
