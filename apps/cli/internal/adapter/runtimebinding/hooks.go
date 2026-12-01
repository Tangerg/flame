package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type Hooks struct{ runtime *Connection }

func (h *Hooks) RepositoryTrust(ctx context.Context, workspacePath string) (workspace.RepositoryHookTrust, error) {
	r := h.runtime
	result, err := r.client.ListHooks(ctx, protocol.ListHooksRequest{
		Workspace: protocol.WorkspaceRef{Path: workspacePath},
	}, r.callOptions())
	if err != nil {
		return workspace.RepositoryHookTrust{}, classifyError(err)
	}
	if result == nil {
		return workspace.RepositoryHookTrust{}, runtimeContractViolation("list hooks returned nil")
	}
	return workspace.RepositoryHookTrust{
		RepositoryRoot: result.RepositoryRoot, Trusted: result.RepositoryTrusted,
	}, nil
}

func (h *Hooks) SetRepositoryTrust(ctx context.Context, repositoryRoot string, trusted bool) error {
	r := h.runtime
	options := r.commandOptions()
	return classifyError(r.client.SetHookTrust(ctx, protocol.SetHookTrustRequest{
		RepositoryRoot: repositoryRoot, Trusted: trusted,
	}, options))
}
