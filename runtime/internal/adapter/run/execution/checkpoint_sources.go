package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	toolcontract "github.com/Tangerg/scope/core/tool"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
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

type interactionRestoration struct {
	checkpoint *interactionCheckpointState
	userTools  map[domaintool.Ref]toolcontract.Tool
}

func (i *InteractionExecutor) restoreInteractionSources(ctx context.Context, checkpoint *interactionCheckpointState) (*interactionRestoration, error) {
	if checkpoint == nil {
		return nil, nil
	}
	restoration := &interactionRestoration{checkpoint: checkpoint}
	var bindings []mcp.UserToolBinding
	for _, capture := range checkpoint.toolGroups {
		for _, binding := range capture.UserMCP {
			if !slices.Contains(bindings, binding) {
				bindings = append(bindings, binding)
			}
		}
	}
	if len(bindings) == 0 {
		return restoration, nil
	}
	userTools, err := i.config.RestoreUserTools(ctx, bindings)
	if _, pending := errors.AsType[*mcpserver.NotConnectedError](err); pending {
		return nil, fmt.Errorf("%w: %w", runs.ErrOriginalSourcePending, err)
	}
	if errors.Is(err, mcp.ErrOriginalCatalogChanged) {
		return nil, fmt.Errorf("%w: %w", runs.ErrExecutorStateLost, err)
	}
	if err != nil {
		return nil, err
	}
	restoration.userTools = userTools
	return restoration, nil
}
