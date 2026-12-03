package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) RepositoryTrust(ctx context.Context, workspacePath string) (workspace.RepositoryHookTrust, error) {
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

func (r *Connection) SetRepositoryTrust(ctx context.Context, repositoryRoot string, trusted bool) error {
	options := r.commandOptions()
	return classifyError(r.client.SetHookTrust(ctx, protocol.SetHookTrustRequest{
		RepositoryRoot: repositoryRoot, Trusted: trusted,
	}, options))
}
