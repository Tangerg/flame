package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) RepositoryTrust(ctx context.Context, workspaceID string) (workspace.RepositoryHookTrust, error) {
	result, err := r.client.ListHooks(ctx, protocol.WorkspaceRequest{WorkspaceID: workspaceID})
	if err != nil {
		return workspace.RepositoryHookTrust{}, classifyError(err)
	}
	if result == nil {
		return workspace.RepositoryHookTrust{}, runtimeContractViolation("list hooks returned nil")
	}
	value := workspace.RepositoryHookTrust{WorkspaceID: workspaceID, Version: result.Version, Trusted: result.Trusted}
	if result.Root != nil {
		value.RepositoryRoot = result.Root.HostPath
	}
	return value, nil
}

func (r *Connection) SetRepositoryTrust(ctx context.Context, current workspace.RepositoryHookTrust, trusted bool) error {
	result, err := r.change(ctx, "hooks.setTrust", current.WorkspaceID, protocol.SetHookTrustRequest{
		WorkspaceID: current.WorkspaceID, Version: current.Version, Trusted: trusted,
	}, r.client.SetHookTrust)
	if err != nil {
		return err
	}
	if result == nil || result.Trusted != trusted || result.Version == current.Version {
		return runtimeContractViolation("trust response did not acknowledge the reviewed repository")
	}
	return nil
}
