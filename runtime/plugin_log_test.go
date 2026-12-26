package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A client learns only that a plugin is unavailable. The person who has to repair
// it finds the reason in the plugin log.
func TestPluginLogSaysWhyAPluginDidNotStart(t *testing.T) {
	config := isolatedConfig(t)
	rt := openTestRuntime(t, config)
	workspace, err := rt.ResolveWorkspace(t.Context(), protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}})
	if err != nil {
		t.Fatal(err)
	}
	askPlugin := func() error {
		_, err := rt.ListSkillProposals(t.Context(), protocol.ListSkillProposalsRequest{WorkspaceID: workspace.ID, Status: protocol.ProposalOpen})
		return err
	}
	if err := askPlugin(); err != nil {
		t.Fatal(err)
	}
	if err := rt.Close(); err != nil {
		t.Fatal(err)
	}
	database, err := filepath.Glob(filepath.Join(config.DataDirectory, "plugins", "data", "*", "skills.db*"))
	if err != nil || len(database) == 0 {
		t.Fatalf("want the database of the Skills plugin, got %v, %v", database, err)
	}
	for _, file := range database {
		if err := os.WriteFile(file, []byte("This file was damaged by something else."), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	rt = openTestRuntime(t, config)
	if err := askPlugin(); !errors.Is(err, protocol.ErrPluginUnavailable) {
		t.Fatalf("a plugin with a damaged database answered %v", err)
	}
	log, err := os.ReadFile(filepath.Join(config.DataDirectory, "plugins.log"))
	if err != nil || !strings.Contains(string(log), "plugin=flame.skills") || !strings.Contains(string(log), "file is not a database") {
		t.Fatalf("the plugin log has no reason: %s, %v", log, err)
	}
}
