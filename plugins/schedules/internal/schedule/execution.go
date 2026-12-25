package schedule

import (
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

// Execution is what one run of a schedule starts.
type Execution struct {
	ProjectID      string               `json:"projectId,omitempty"`
	Title          string               `json:"title"`
	Instructions   string               `json:"instructions"`
	WorkspaceID    string               `json:"workspaceId,omitempty"`
	ModelSelection flamemodel.Selection `json:"modelSelection"`
}

func (e Execution) validate() error {
	if _, err := identity.ParseOptionalProject(e.ProjectID); err != nil {
		return ErrInvalidProject.Wrap(err)
	}
	return validateInstructions(e.Instructions)
}
