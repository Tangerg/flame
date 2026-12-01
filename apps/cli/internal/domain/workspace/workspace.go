package workspace

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

var ErrVersionControlUnavailable = errors.New("version control unavailable")

type Workspace struct {
	Path           string
	RepositoryRoot string
	Availability   protocol.WorkspaceAvailability
}

func (w Workspace) IsAvailable() bool { return w.Availability == protocol.WorkspaceAvailable }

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
