package protocol

//flame:enum
type TreeState string

const (
	TreePreparing           TreeState = "preparing"
	TreeReady               TreeState = "ready"
	TreeHandingOff          TreeState = "handingOff"
	TreeReleasing           TreeState = "releasing"
	TreeReleased            TreeState = "released"
	TreeFailed              TreeState = "failed"
	TreeNeedsReconciliation TreeState = "needsReconciliation"
)

type TaskTree struct {
	ID          string       `json:"id"`
	Version     string       `json:"version"`
	SourceID    string       `json:"sourceId"`
	WorkspaceID string       `json:"workspaceId,omitempty"`
	BaseCommit  string       `json:"baseCommit"`
	State       TreeState    `json:"state"`
	Available   bool         `json:"available"`
	Setup       *Setup       `json:"setup,omitzero"`
	Effects     []Effect     `json:"effects"`
	Problem     *FailureData `json:"problem,omitzero"`
}
type Setup struct {
	Command  string       `json:"command"`
	ExitCode *int         `json:"exitCode,omitzero"`
	Output   []Block      `json:"output,omitzero"`
	Problem  *FailureData `json:"problem,omitzero"`
}
type Handoff struct {
	Preview     Preview  `json:"preview"`
	Task        TaskTree `json:"task"`
	Target      Checkout `json:"target"`
	Digest      string   `json:"digest"`
	Patch       Content  `json:"patch"`
	Conflicts   []string `json:"conflicts"`
	PlannedRoot *Root    `json:"plannedRoot,omitzero"`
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
