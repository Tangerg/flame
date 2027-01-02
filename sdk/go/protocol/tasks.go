package protocol

import "time"

//flame:enum
type TreeState string

const (
	TreePreparing  TreeState = "preparing"
	TreeReady      TreeState = "ready"
	TreeHandingOff TreeState = "handingOff"
	TreeReleasing  TreeState = "releasing"
	TreeReleased   TreeState = "released"
)

type TaskTree struct {
	ID          string    `json:"id"`
	Version     string    `json:"version"`
	SourceID    string    `json:"sourceId"`
	WorkspaceID string    `json:"workspaceId,omitempty"`
	BaseCommit  string    `json:"baseCommit"`
	State       TreeState `json:"state"`
	Available   bool      `json:"available"`
	Setup       *Setup    `json:"setup,omitzero"`
	UpdatedAt   time.Time `json:"updatedAt,omitzero"`
}
type Setup struct {
	Command  string       `json:"command"`
	ExitCode *int         `json:"exitCode,omitzero"`
	Output   []Block      `json:"output,omitzero"`
	Problem  *FailureData `json:"problem,omitzero"`
}
type HandoffFile struct {
	Path         string     `json:"path"`
	OldPath      string     `json:"oldPath,omitempty"`
	Kind         ChangeKind `json:"kind"`
	AddedLines   int        `json:"addedLines"`
	DeletedLines int        `json:"deletedLines"`
	// Concatenate the fragments in file order to recover the reviewed Git patch.
	Fragments []string `json:"fragments"`
}

// HandoffTarget identifies the clean destination reviewed with this patch.
// A detached HEAD has no branch.
type HandoffTarget struct {
	Head   string `json:"head"`
	Branch string `json:"branch,omitempty"`
}

type Handoff struct {
	Preview Preview       `json:"preview"`
	Task    TaskTree      `json:"task"`
	Target  HandoffTarget `json:"target"`
	Digest  string        `json:"digest"`
	Files   []HandoffFile `json:"files"`
}

type ListTasksRequest struct {
	PageQuery
	SourceID    string `json:"sourceId,omitempty"`
	WorkspaceID string `json:"workspaceId,omitempty"`
	TaskID      string `json:"taskId,omitempty"`
}

type TreeCatalog struct {
	Page[TaskTree]
	Sources []Workspace `json:"sources"`
}

type CreateTaskRequest struct {
	SourceID string `json:"sourceId"`
	Revision string `json:"revision"`
	Base     string `json:"base"`
	Setup    string `json:"setup,omitempty"`
}

type TaskKey struct {
	TaskID  string `json:"taskId"`
	Version string `json:"version"`
}

type HandoffRequest struct {
	Preview Preview `json:"preview"`
	Digest  string  `json:"digest"`
}
