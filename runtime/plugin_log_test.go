package runtime

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/protocol"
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
	if log := pluginLog(); log != "" {
		t.Fatalf("nothing went wrong, but the plugin log has: %s", log)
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
	if log := pluginLog(); !strings.Contains(log, "plugin=flame.skills") || !strings.Contains(log, "file is not a database") {
		t.Fatalf("the plugin log has no reason: %s", log)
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
