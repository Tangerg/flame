package execution

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

func (i *interactionSession) captureToolGroups() (map[domaintool.Group]toolset.Capture, error) {
	deployments, err := i.state.boundDeployments()
	if err != nil {
		return nil, err
	}
	captures := make(map[domaintool.Group]toolset.Capture, len(deployments.toolGroups))
	for group, tools := range deployments.toolGroups {
		capture, err := tools.manifest.Capture()
		if err != nil {
			return nil, fmt.Errorf("execution: capture %s Tools: %w", group, err)
		}
		captures[group] = capture
	}
	return captures, nil
}

func validateCapturedToolGroups(groups map[domaintool.Group]toolset.Capture) error {
	if _, found := groups[domaintool.GroupRoot]; !found {
		return errors.New("execution: checkpoint root Tool group is required")
	}
	for group, capture := range groups {
		if !group.Valid() {
			return fmt.Errorf("execution: invalid captured Tool group %q", group)
		}
		if err := capture.Validate(); err != nil {
			return fmt.Errorf("execution: validate %s Tool group: %w", group, err)
		}
	}
	return nil
}
