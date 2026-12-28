package workspace

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

var ErrVersionControlUnavailable = errors.New("version control unavailable")

// A binding identifies the location used by a session. Catalog activity
// can change without moving a session or replacing its watchers.
type Binding struct {
	ID           string                  `json:"id"`
	Path         string                  `json:"path"`
	RepositoryID string                  `json:"repositoryId,omitzero"`
	State        protocol.WorkspaceState `json:"availability"`
}

func BindingOf(w protocol.Workspace) Binding {
	return Binding{ID: w.ID, Path: w.Root.HostPath, RepositoryID: w.RepositoryID, State: w.State}
}

func (b Binding) IsAvailable() bool { return b.State == protocol.WorkspaceReady }

type TaskDirectory struct {
	ID, BaseCommit string
	Workspace      Binding
}

type TaskCatalog struct {
	Source   Binding
	Revision string
	Tasks    []TaskDirectory
}
