package plugin

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// OfferedTool identifies a Tool that a release offers. The release is the
// authority of its Tools, so a permission for one ends with the release.
func OfferedTool(release Dependency, name string) (tool.Identity, error) {
	ref, err := tool.Plugin(release.InstallationID, name)
	if err != nil {
		return tool.Identity{}, err
	}
	return tool.Identity{Ref: ref, Authority: release.Digest}, nil
}

// ToolRelease is the release that offered a Tool, if a plugin did.
func ToolRelease(offered tool.Identity) (Dependency, bool) {
	installation, installed := offered.Ref.Source().Plugin()
	if !installed {
		return Dependency{}, false
	}
	return Dependency{InstallationID: installation, Digest: offered.Authority}, true
}

// InstallationTarget is what a call to a whole installation names.
func InstallationTarget(installation identity.InstallationID) framecall.Target {
	return framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()}
}
