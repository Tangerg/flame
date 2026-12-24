package builtin

type CommandResult struct {
	Output   string             `json:"output"`
	ExitCode *int               `json:"exitCode,omitzero"`
	Page     *CommandOutputPage `json:"page,omitzero"`
}

type CommandOutputPage struct {
	ShellID    string `json:"shellId,omitempty"`
	Status     string `json:"status,omitempty"`
	Offset     int64  `json:"offset"`
	NextOffset int64  `json:"nextOffset"`
	HasMore    bool   `json:"hasMore"`
	Dropped    bool   `json:"dropped"`
	Problem    string `json:"problem,omitempty"`
}

type SearchResult struct {
	Hits      []SearchHit     `json:"hits"`
	Total     *int            `json:"total,omitzero"`
	Complete  *bool           `json:"complete,omitzero"`
	Truncated bool            `json:"truncated,omitzero"`
	Coverage  *SearchCoverage `json:"coverage,omitzero"`
}

type SearchCoverage struct {
	ScannedFiles   int   `json:"scannedFiles"`
	SkippedFiles   int   `json:"skippedFiles"`
	RemainingPaths int   `json:"remainingPaths"`
	SourceBytes    int64 `json:"sourceBytes"`
}

type SearchHit struct {
	Path       string `json:"path"`
	Snippet    string `json:"snippet,omitempty"`
	LineNumber int    `json:"lineNumber,omitzero"`
}

type PatchResult struct {
	Changes []AppliedChange `json:"changes"`
}

type ChangeStatus string

const (
	Added    ChangeStatus = "added"
	Deleted  ChangeStatus = "deleted"
	Modified ChangeStatus = "modified"
	Moved    ChangeStatus = "moved"
)

func (ChangeStatus) Values() []string {
	return []string{string(Added), string(Deleted), string(Modified), string(Moved)}
}

type AppliedChange struct {
	Path   string       `json:"path"`
	Status ChangeStatus `json:"status"`
	From   string       `json:"from,omitempty"`
	Hunks  int          `json:"hunks"`
}

type ScriptResult struct {
	Status ScriptStatus `json:"status"`
	Error  string       `json:"error,omitempty"`
	Output string       `json:"output"`
	Calls  []ScriptCall `json:"calls"`
}

type ScriptStatus string

const (
	ScriptCompleted           ScriptStatus = "completed"
	ScriptFailed              ScriptStatus = "failed"
	ScriptTimedOut            ScriptStatus = "timedOut"
	ScriptCallLimitExceeded   ScriptStatus = "callLimitExceeded"
	ScriptOutputLimitExceeded ScriptStatus = "outputLimitExceeded"
	ScriptResultLimitExceeded ScriptStatus = "resultLimitExceeded"
	ScriptCanceled            ScriptStatus = "canceled"
)

func (ScriptStatus) Values() []string {
	return []string{
		string(ScriptCompleted), string(ScriptFailed), string(ScriptTimedOut),
		string(ScriptCallLimitExceeded), string(ScriptOutputLimitExceeded), string(ScriptResultLimitExceeded),
		string(ScriptCanceled),
	}
}

// ScriptCall records one Tool call a script requested. Source is the canonical
// Tool reference and is empty when the script named no callable Tool.
type ScriptCall struct {
	Tool      string           `json:"tool"`
	Source    string           `json:"source,omitempty"`
	Arguments map[string]any   `json:"arguments,omitzero"`
	Status    ScriptCallStatus `json:"status"`
	Error     string           `json:"error,omitempty"`
	Result    any              `json:"result,omitzero"`
	// OmittedBytes is the size of a succeeded call's result that the script
	// never received; every result the script received is in Result.
	OmittedBytes int `json:"omittedBytes,omitzero"`
}

type ScriptCallStatus string

const (
	ScriptCallSucceeded ScriptCallStatus = "succeeded"
	ScriptCallFailed    ScriptCallStatus = "failed"
	ScriptCallRejected  ScriptCallStatus = "rejected"
	// The call started but the script ended before its outcome arrived.
	ScriptCallUnconfirmed ScriptCallStatus = "unconfirmed"
	// The script requested the call but it never started.
	ScriptCallNotDispatched ScriptCallStatus = "notDispatched"
)

func (ScriptCallStatus) Values() []string {
	return []string{
		string(ScriptCallSucceeded), string(ScriptCallFailed), string(ScriptCallRejected),
		string(ScriptCallUnconfirmed), string(ScriptCallNotDispatched),
	}
}
