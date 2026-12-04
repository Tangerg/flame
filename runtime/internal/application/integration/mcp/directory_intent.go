package mcp

import (
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	wire "github.com/Tangerg/flame/packages/go-sdk/mcpconnector"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type DirectoryIntent struct {
	Source     extension.ContributionSource `json:"source"`
	Invocation framecall.Invocation         `json:"invocation"`
	Change     wire.Change                  `json:"change"`
}

func (i DirectoryIntent) Validate() error {
	if err := i.Source.Validate(); err != nil {
		return err
	}
	if err := extension.ValidateInvocation(i.Invocation); err != nil {
		return err
	}
	if i.Invocation.Target != (framecall.Target{Scope: extension.ScopeInstallation, Reference: i.Source.InstallationID}) {
		return errors.New("mcp: directory invocation target differs from its connector")
	}
	if !i.Change.Valid() {
		return errors.New("mcp: invalid directory change")
	}
	return nil
}

type PendingDirectoryChange struct {
	Intent  DirectoryIntent
	Receipt operation.ReplayClaim
}

type LaunchGrant struct {
	Connection mcpserver.Connection
	Proposal   *DirectoryIntent
}
