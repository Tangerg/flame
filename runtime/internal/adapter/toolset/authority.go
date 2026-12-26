package toolset

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type installations interface {
	Get(context.Context, identity.InstallationID) (plugin.Snapshot, bool, error)
}

type servers interface {
	Get(context.Context, mcpserver.Name) (mcpserver.Server, bool, error)
}

type Authorities struct {
	installations installations
	servers       servers
}

func NewAuthorities(installations installations, servers servers) *Authorities {
	return &Authorities{installations: installations, servers: servers}
}

// Authority is what the permissions for the Tools of a source stand for now,
// also while the source is turned off.
func (a *Authorities) Authority(ctx context.Context, source tool.Source) (framevalue.Digest, bool, error) {
	switch source.Kind() {
	case tool.BuiltInKind:
		return framevalue.Digest{}, true, nil
	case tool.PluginKind:
		installation, _ := source.Plugin()
		installed, found, err := a.installations.Get(ctx, installation)
		if err != nil || !found {
			return framevalue.Digest{}, false, err
		}
		return installed.Selected.Digest(), true, nil
	case tool.MCPKind:
		name, _ := source.MCP()
		server, found, err := a.servers.Get(ctx, name)
		if err != nil || !found {
			return framevalue.Digest{}, false, err
		}
		return server.AuthorityFingerprint(), true, nil
	default:
		return framevalue.Digest{}, false, fmt.Errorf("toolset: unsupported source %q", source.Kind())
	}
}
