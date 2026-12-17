package protocol

import "time"

type SessionShellRequest struct {
	SessionID string `json:"sessionId"`
	ShellID   string `json:"shellId"`
}

type ReadSessionShellRequest struct {
	SessionShellRequest
	Offset int64 `json:"offset,omitzero" jsonschema:"minimum=0"`
}

type SessionShell struct {
	ID        string     `json:"id"`
	Command   string     `json:"command"`
	Directory string     `json:"directory"`
	StartedAt time.Time  `json:"startedAt"`
	Exit      *ShellExit `json:"exit,omitzero"`
}

type ShellExit struct {
	Code           int    `json:"code"`
	Info           string `json:"info"`
	Killed         bool   `json:"killed"`
	DurationMillis int64  `json:"durationMillis"`
}

type SessionShellOutput struct {
	ShellID    string     `json:"shellId"`
	Base64     string     `json:"base64"`
	Offset     int64      `json:"offset"`
	NextOffset int64      `json:"nextOffset"`
	HasMore    bool       `json:"hasMore"`
	Dropped    bool       `json:"dropped"`
	Exit       *ShellExit `json:"exit,omitzero"`
	Issue      string     `json:"issue,omitzero"`
}

// Exit can already be known while there are still pages to deliver.
func (p SessionShellOutput) Terminal() bool {
	return !p.HasMore && (p.Exit != nil || p.Dropped || p.Issue != "")
}
