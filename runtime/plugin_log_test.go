package runtime

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// A client learns only that a plugin is unavailable. The person who has to repair
// it finds the reason in the plugin log, and nothing else.
func TestPluginLogHoldsOnlyWhatWentWrong(t *testing.T) {
	config := isolatedConfig(t)
	pluginLog := func() string {
		t.Helper()
		log, err := os.ReadFile(filepath.Join(config.DataDirectory, "plugins.log"))
		if err != nil {
			t.Fatal(err)
		}
		return string(log)
	}
	rt := openTestRuntime(t, config)
	workspace, err := rt.ResolveWorkspace(t.Context(), protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}})
	if err != nil {
		t.Fatal(err)
	}
	installed, err := rt.ListPlugins(t.Context(), protocol.ListPluginsRequest{PageQuery: protocol.PageQuery{Limit: new(100)}})
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(installed.Data, func(installation protocol.PluginInstallation) bool {
		return installation.Selected.Name == "flame.usagereports"
	})
	reports, err := rt.GetPluginRelease(t.Context(), protocol.ReleaseID{
		InstallationID: installed.Data[index].ID, Release: installed.Data[index].Selected.Digest,
	})
	if err != nil {
		t.Fatal(err)
	}
	askSkills := func() error {
		_, err := rt.ListSkillProposals(t.Context(), protocol.ListSkillProposalsRequest{WorkspaceID: workspace.ID, Status: protocol.ProposalOpen})
		return err
	}
	askReports := func() error {
		_, err := rt.CallPlugin(t.Context(), protocol.CallPluginRequest{InvocationTarget: protocol.InvocationTarget{
			Source: reports.Contributions[0].Source, Operation: testsupport.UsageReportsListV2Method,
			Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: reports.InstallationID},
		}, Input: []byte("{}")}, protocol.CommandOptions{})
		return err
	}
	if err := errors.Join(askSkills(), askReports()); err != nil {
		t.Fatal(err)
	}
	if err := rt.Close(); err != nil {
		t.Fatal(err)
	}
	if log := pluginLog(); log != "" {
		t.Fatalf("nothing went wrong, but the plugin log has: %s", log)
	}
	databases := func(name string) []string {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(config.DataDirectory, "plugins", "data", "*", name+"*"))
		if err != nil || len(files) == 0 {
			t.Fatalf("want the database %s, got %v, %v", name, files, err)
		}
		return files
	}
	for _, file := range databases("skills.db") {
		if err := os.WriteFile(file, []byte("This file was damaged by something else."), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range databases("reports.db") {
		db, err := disttest.OpenExistingSQLite(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "DROP TABLE reports; CREATE TABLE reports (id TEXT PRIMARY KEY)"); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}

	rt = openTestRuntime(t, config)
	if err := askSkills(); !errors.Is(err, protocol.ErrPluginUnavailable) {
		t.Fatalf("a plugin with a damaged database answered %v", err)
	}
	if err := askReports(); !errors.Is(err, protocol.ErrPluginUnavailable) {
		t.Fatalf("a plugin with the database of another release answered %v", err)
	}
	log := pluginLog()
	for _, reason := range []string{
		"plugin=flame.skills", "file is not a database",
		"flame.usagereports: ", "reports.db was created with another schema; use a new file",
	} {
		if !strings.Contains(log, reason) {
			t.Fatalf("the plugin log does not say %q: %s", reason, log)
		}
	}
}

// Runtime closes the connection without a request when it gives up a start, as it
// does when it is closed meanwhile. The backend then answers nobody.
func TestBackendWithoutItsHostReportsNoFailure(t *testing.T) {
	distribution, _, err := localruntime.CurrentDistribution()
	if err != nil {
		t.Fatal(err)
	}
	node, err := distribution.Node()
	if err != nil {
		t.Fatal(err)
	}
	requests, host, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer requests.Close()
	defer host.Close()
	unread, answers, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer answers.Close()
	if err := unread.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := host.WriteString(`{"id":"1","method":"hello","params":{}}` + "\n"); err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(distribution.Directory(), "plugins", "usagereports")
	backend := exec.CommandContext(t.Context(), node.Command(), node.Arguments(filepath.Join(release, "backend", "start.mjs"))...)
	backend.Env = append(os.Environ(),
		process.NameVariable+"=flame.usagereports", process.RootVariable+"="+release, process.DataVariable+"="+t.TempDir())
	var log bytes.Buffer
	backend.Stdin, backend.Stdout, backend.Stderr = requests, answers, &log
	if err := backend.Run(); err != nil || log.Len() != 0 {
		t.Fatalf("the backend ended with %v and reported: %s", err, &log)
	}
}
