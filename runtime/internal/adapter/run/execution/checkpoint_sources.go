package execution

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

func (i *interactionDeploymentSet) captureToolGroups() map[tool.Group]toolset.Capture {
	captures := make(map[tool.Group]toolset.Capture, len(i.toolGroups))
	for group, tools := range i.toolGroups {
		captures[group] = tools.manifest.Capture
	}
	return captures
}

func validateCapturedToolGroups(groups map[tool.Group]toolset.Capture) error {
	if _, found := groups[tool.GroupRoot]; !found {
		return errors.New("checkpoint root tool group is required")
	}
	for group, capture := range groups {
		if !group.Valid() {
			return fmt.Errorf("invalid captured tool group %q", group)
		}
		if err := capture.Validate(); err != nil {
			return fmt.Errorf("validate %s tool group: %w", group, err)
		}
	}
	return nil
}
