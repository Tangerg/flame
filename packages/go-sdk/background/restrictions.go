package background

// Restrictions limits a background Run to a new Session with an explicit
// workspace and local read/search tools plus the listed operations.
type Restrictions struct {
	Tools          []ToolAccess `json:"tools"`
	ExactModel     bool         `json:"exactModel,omitzero"`
	DirectChildren bool         `json:"directChildren,omitzero"`
}

type ToolAccess string

const (
	EditWorkspace ToolAccess = "editWorkspace"
	AskUser       ToolAccess = "askUser"
	Plan          ToolAccess = "plan"
)

func (ToolAccess) Values() []string {
	return []string{string(EditWorkspace), string(AskUser), string(Plan)}
}
