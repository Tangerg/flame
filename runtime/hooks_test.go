package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestRuntimeHookTrustAndRevocationSurviveRestart(t *testing.T) {
	config := isolatedConfig(t)
	if err := os.Mkdir(filepath.Join(config.DefaultWorkspacePath, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{config.UserHomePath, config.DefaultWorkspacePath} {
		if err := os.Mkdir(filepath.Join(root, ".flame"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".flame", "hooks.json"), []byte(`{"hooks":[{"event":"SessionStart","inject":"context"}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	current := openTestRuntime(t, config)
	workspace, err := current.ResolveWorkspace(t.Context(), protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}})
	if err != nil {
		t.Fatal(err)
	}
	inspect := func(trusted bool) string {
		t.Helper()
		result, err := current.ListHooks(t.Context(), protocol.WorkspaceRequest{WorkspaceID: workspace.ID})
		if err != nil {
			t.Fatal(err)
		}
		if result.Root == nil || result.Root.ID != workspace.ID || result.Trusted != trusted || len(result.Items) != 2 {
			t.Fatalf("ListHooks = %+v, want global and project hooks with trust %v", result, trusted)
		}
		for _, hook := range result.Items {
			if want := hook.Scope == protocol.HookScopeGlobal || trusted; hook.Active != want {
				t.Fatalf("hook = %+v, want active %v", hook, want)
			}
		}
		return result.Version
	}
	version := inspect(false)
	for _, change := range []struct {
		trusted bool
		key     string
	}{
		{trusted: true, key: "runtime-trust-project-hooks"},
		{trusted: false, key: "runtime-revoke-project-hooks"},
	} {
		changed, err := current.SetHookTrust(t.Context(), protocol.SetHookTrustRequest{
			WorkspaceID: workspace.ID, Version: version, Trusted: change.trusted,
		}, protocol.CommandOptions{IdempotencyKey: change.key})
		if err != nil {
			t.Fatal(err)
		}
		if changed.Trusted != change.trusted || changed.Version == version || inspect(change.trusted) != changed.Version {
			t.Fatalf("trust reply not committed: %+v", changed)
		}
		version = changed.Version
		current = restartRuntime(t, current, config)
		if inspect(change.trusted) != version {
			t.Fatal("trust revision changed on restart")
		}
	}
}
