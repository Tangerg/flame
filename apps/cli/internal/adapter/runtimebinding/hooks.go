package runtimebinding

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type hookBinding interface {
	ListHooks(context.Context, protocol.ListHooksRequest, protocol.CallOptions) (*protocol.HooksListResult, error)
	SetHookTrust(context.Context, protocol.SetHookTrustRequest, protocol.CommandOptions) error
}

type Hooks struct{ runtime *Connection }

func (h *Hooks) RepositoryTrust(ctx context.Context, workspacePath string) (workspace.RepositoryHookTrust, error) {
	r := h.runtime
	workspacePath = strings.TrimSpace(workspacePath)
	if workspacePath == "" {
		return workspace.RepositoryHookTrust{}, errors.New("list hooks: workspace is empty")
	}
	result, err := r.hooks.ListHooks(ctx, protocol.ListHooksRequest{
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
	repositoryRoot = strings.TrimSpace(repositoryRoot)
	if repositoryRoot == "" {
		return errors.New("set hook trust: repository root is empty")
	}
	options := r.commandOptions()
	return classifyError(r.hooks.SetHookTrust(ctx, protocol.SetHookTrustRequest{
		RepositoryRoot: repositoryRoot, Trusted: trusted,
	}, options))
}
