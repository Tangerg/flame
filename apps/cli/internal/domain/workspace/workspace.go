package workspace

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

var ErrVersionControlUnavailable = errors.New("version control unavailable")

type Workspace struct {
	ID             string
	Path           string
	RepositoryRoot string
	State          protocol.WorkspaceState
}

func (w Workspace) IsAvailable() bool { return w.State == protocol.WorkspaceReady }

type Summary struct {
	Workspace  Workspace
	Name       string
	Sessions   int
	LastActive *time.Time
}

func (s Summary) Clone() Summary {
	if s.LastActive != nil {
		s.LastActive = new(*s.LastActive)
	}
	return s
}

type TaskDirectory struct {
	ID, BaseCommit string
	Workspace      Workspace
}

type TaskCatalog struct {
	Source   Workspace
	Revision string
	Tasks    []TaskDirectory
}
