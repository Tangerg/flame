package mcp

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type DirectoryIntent struct {
	Connector  plugin.BindingChoice `json:"connector"`
	Invocation framecall.Invocation `json:"invocation"`
	Change     wire.Change          `json:"change"`
}

func (i DirectoryIntent) Validate() error {
	if err := i.Connector.Validate(); err != nil {
		return err
	}
	if err := extension.ValidateInvocation(i.Invocation); err != nil {
		return err
	}
	if i.Invocation.Target != (framecall.Target{Scope: extension.ScopeInstallation, Reference: i.Connector.Installation.String()}) {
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

type DirectoryResult struct {
	ID        mcpserver.ID
	Saved     *Server
	RemovedAt time.Time
}

type LaunchGrant struct {
	Connection mcpserver.Connection
	Proposal   *DirectoryIntent
}
