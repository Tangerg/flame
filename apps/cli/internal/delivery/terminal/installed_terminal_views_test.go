package terminal

import (
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalManagementViewsFollowTheInstalledPackages(t *testing.T) {
	connection, session := openSessionNavigationRuntime(t)
	installed, err := connection.ListPlugins(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for pkg, command := range map[string]string{"flame.providers": "providers", "flame.mcp": "mcp", "flame.skills": "skill-library", "flame.hooks": "hooks"} {
		index := slices.IndexFunc(installed, func(installation protocol.PluginInstallation) bool { return installation.Selected.Name == pkg })
		if index < 0 {
			t.Fatalf("distribution has no %s package", pkg)
		}
		installation := installed[index]
		if installation.Presentation != protocol.PluginPresentationAdmitted ||
			!slices.ContainsFunc(installation.Selected.TerminalViews, func(view protocol.PluginTerminalView) bool { return view.ID == command }) {
			t.Fatalf("%s did not provide its %q view: presentation %v, views %+v, diagnostics %+v", pkg, command, installation.Presentation, installation.Selected.TerminalViews, installation.Selected.Diagnostics)
		}
	}
	hooks := slices.IndexFunc(installed, func(installation protocol.PluginInstallation) bool {
		return installation.Selected.Name == "flame.hooks"
	})
	if hooks < 0 {
		t.Fatal("the distribution has no Hooks package")
	}
	host := openSessionNavigationTerminal(t, connection, connection, session)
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

	command("/providers")
	host.Shows(t, "Model providers")
	press(input.Esc)
	command("/skill-library")
	host.Shows(t, "Managed Skill library")
	press(input.Esc)
	command("/hooks")
	host.Shows(t, "Repository trusted false")
	if _, err := connection.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
		InstallationID: installed[hooks].ID, Enabled: false,
	}, ""); err != nil {
		t.Fatal(err)
	}
	host.Hides(t, "Repository trusted false")
	command("/hooks ")
	host.Shows(t, "unknown command: /hooks")
	press(input.Esc)
	press(input.Esc)
	command("/providers")
	host.Shows(t, "Model providers")
}
