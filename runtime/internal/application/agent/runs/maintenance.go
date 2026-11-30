package runs

import (
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

type Maintainer struct {
	Release      plugin.Dependency
	Contribution plugin.ContributionID
}

type MaintenancePlan struct {
	RunID        identity.RunID
	SessionID    identity.SessionID
	Workspace    string
	Project      identity.ProjectID
	MessageCount int
	Transcript   string
	Maintainers  []Maintainer
}
