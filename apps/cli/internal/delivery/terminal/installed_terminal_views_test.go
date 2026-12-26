package terminal

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalManagementViewsFollowTheInstalledPackages(t *testing.T) {
	connection, session := openSessionNavigationRuntime(t)
	if err := os.WriteFile(filepath.Join(session.Workspace.Path, "AGENTS.md"), []byte("Run every check.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	installed, err := pluginview.Packages(t.Context(), connection)
	if err != nil {
		t.Fatal(err)
	}
	for pkg, command := range map[string]string{"flame.agentdocs": "agent-docs", "flame.mcp": "mcp", "flame.skills": "skill-library", "flame.hooks": "hooks"} {
		index := slices.IndexFunc(installed, func(installation pluginview.Package) bool { return installation.Selected.Name == pkg })
		if index < 0 {
			t.Fatalf("distribution has no %s package", pkg)
		}
		installation := installed[index]
		if installation.Presentation != protocol.PluginPresentationAdmitted ||
			!slices.ContainsFunc(installation.Release.TerminalViews, func(view protocol.PluginTerminalView) bool { return view.ID == command }) {
			t.Fatalf("%s did not provide its %q view: presentation %v, views %+v", pkg, command, installation.Presentation, installation.Release.TerminalViews)
		}
	}
	hooks := slices.IndexFunc(installed, func(installation pluginview.Package) bool {
		return installation.Selected.Name == "flame.hooks"
	})
	if hooks < 0 {
		t.Fatal("the distribution has no Hooks package")
	}
	host := openSessionNavigationTerminal(t, connection, session)
	press := func(key input.Code) {
		t.Helper()
		if !host.Press(key) {
			t.Fatalf("terminal refused key %v", key)
		}
	}
	command := func(text string) {
		t.Helper()
		if !host.Type(text) {
			t.Fatalf("terminal refused %s", text)
		}
		press(input.Enter)
	}

	command("/agent-docs")
	host.Shows(t, "Limit 32768")
	host.Shows(t, "AGENTS.md documents")
	press(input.Esc)
	command("/mcp")
	host.Shows(t, "MCP servers")
	press(input.Esc)
	command("/skill-library")
	host.Shows(t, "Managed Skill library")
	press(input.Esc)
	command("/hooks")
	host.Shows(t, "Repository trusted no")
	if _, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
		ReleaseID: installed[hooks].Release.ReleaseID, Version: installed[hooks].Version, Enabled: false,
	}); err != nil {
		t.Fatal(err)
	}
	host.Hides(t, "Repository trusted no")
	command("/hooks ")
	host.Shows(t, "unknown command: /hooks")
	press(input.Esc)
	press(input.Esc)
	command("/mcp")
	host.Shows(t, "MCP servers")
}
