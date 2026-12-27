package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMain(tests *testing.M) {
	os.Exit(disttest.Run(tests, prepareCLI))
}

func prepareCLI(ctx context.Context, deployment localruntime.Distribution) error {
	if err := runtimefixture.BuildRuntimeCompanions(ctx, deployment); err != nil {
		return err
	}
	binary := standalonePath(deployment)
	if err := os.Mkdir(filepath.Dir(binary), filesystem.PrivateDirectoryMode); err != nil {
		return err
	}
	build := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build standalone CLI: %w\n%s", err, output)
	}
	return nil
}

// A standalone installation must not discover the test Runtime beside its executable.
func standalonePath(deployment localruntime.Distribution) string {
	name := "flame"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(deployment.Directory(), "standalone", name)
}

func standaloneBinary(t *testing.T) string {
	t.Helper()
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		t.Fatal(err)
	}
	return standalonePath(deployment)
}

func TestShippedExampleIsValidCLIConfiguration(t *testing.T) {
	environment := terminalTestEnvironment(t, map[string]string{
		"FLAME_CLI_PROVIDER": "", "FLAME_CLI_MODEL": "",
	})
	output := runTestBinary(t, standaloneBinary(t), environment,
		"--config", filepath.Join("config", "config.example.yaml"), "config", "show")
	config := decodeCommandJSON[settings.Config](t, output, "shipped CLI example")
	if config.Provider != "" || config.Model != "" {
		t.Fatalf("example model override = %q/%q, want omitted", config.Provider, config.Model)
	}
}

func TestWorkspaceCannotTurnTypingIntoDictation(t *testing.T) {
	workspace := t.TempDir()
	config := filepath.Join(workspace, ".flame.yaml")
	if err := os.WriteFile(config, []byte("keys:\n  voice: [a]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	binary := standaloneBinary(t)
	cmd := exec.CommandContext(t.Context(), binary, "config", "show")
	cmd.Dir = workspace
	cmd.Env = terminalTestEnvironment(t, nil)
	if output, err := cmd.CombinedOutput(); err == nil || !bytes.Contains(output, []byte("keys.voice cannot be set by a project")) {
		t.Fatalf("workspace could bind a typing key to voice input: %s, %v", output, err)
	}
	output := runTestBinary(t, binary, cmd.Env, "--config", config, "config", "show")
	settingsFile := decodeCommandJSON[settings.Config](t, output, "explicit voice binding")
	if got := settingsFile.Keys[settings.ActionVoice]; len(got) != 1 || got[0] != "a" {
		t.Fatalf("explicit voice binding = %v", got)
	}
}

func TestStandaloneCLIUsesTheSelectedRuntime(t *testing.T) {
	binary := standaloneBinary(t)
	ambientHome := t.TempDir()
	t.Setenv("FLAME_HOME", ambientHome)
	environment := terminalTestEnvironment(t, map[string]string{
		"FLAME_PROVIDER": "anthropic", "FLAME_MODEL": "claude-opus-5", "FLAME_APIKEY": "test-key",
		"FLAME_BASEURL": "http://127.0.0.1:1", "OTEL_SDK_DISABLED": "true",
		"XDG_CONFIG_HOME": t.TempDir(),
	})
	flameHome := isolatedProductHome(t, environment, ambientHome)
	data, err := localruntime.DataDirectoryUnder(flameHome)
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), filepath.Base(binary))
	if err := os.Symlink(binary, linked); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), linked, "--workspace", t.TempDir())
	command.Env = environment
	output, err := command.CombinedOutput()
	exit, exited := errors.AsType[*exec.ExitError](err)
	if !exited || exit.ExitCode() != 1 || !bytes.Contains(output, []byte("no terminal to draw on")) {
		t.Fatalf("interactive command without a terminal = %v\n%s", err, output)
	}
	if _, err := os.Stat(data.DatabasePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("refused interactive command opened the Runtime database: %v", err)
	}

	var remote runtimefixture.Service
	if !t.Run("connected", func(t *testing.T) {
		remote = runtimefixture.StartService(t, t.TempDir(), environment)
		environment := append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token)
		profile := decodeCommandJSON[protocol.DiscoverResponse](t, runTestBinary(t, linked, environment, "runtime", "info", "--json"), "remote Runtime profile")
		if profile.Revision == "" || profile.InstanceID == "" || len(profile.Methods) == 0 {
			t.Fatalf("incomplete remote Runtime profile: %+v", profile)
		}
		if _, err := os.Stat(data.DatabasePath()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("client created a Runtime database: %v", err)
		}

		sessions := decodeCommandJSON[struct {
			Items []jsontext.Value `json:"items"`
		}](t, runTestBinary(t, linked, environment, "sessions", "ls", "--json"), "remote session page")
		if len(sessions.Items) != 0 {
			t.Fatalf("fresh remote Runtime sessions = %d, want 0", len(sessions.Items))
		}
		for _, catalog := range []string{"sessions", "runs"} {
			command := exec.CommandContext(t.Context(), linked, catalog, "ls", "--limit=0", "--json")
			command.Env = environment
			output, err := command.CombinedOutput()
			exit, ok := errors.AsType[*exec.ExitError](err)
			if !ok || exit.ExitCode() != 1 || !bytes.Contains(output, []byte("--limit must be between 1 and 100")) {
				t.Fatalf("%s accepted or misreported an explicit zero limit: %v\n%s", catalog, err, output)
			}
		}
	}) {
		return
	}
	command = exec.CommandContext(t.Context(), linked, "--runtime-url", remote.Endpoint, "sessions", "ls", "--json")
	command.Env = environment
	output, err = command.Output()
	exit, exited = errors.AsType[*exec.ExitError](err)
	if !exited || exit.ExitCode() != 1 || !bytes.Contains(exit.Stderr, []byte("--runtime-url")) || len(output) != 0 {
		t.Fatalf("query after Runtime stopped = %v, stdout = %q, exit = %+v", err, output, exit)
	}
	if _, err := os.Stat(data.DatabasePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disconnected CLI created a Runtime database: %v", err)
	}
	entries, err := os.ReadDir(ambientHome)
	if err != nil || len(entries) != 0 {
		t.Fatalf("child process changed the ambient product home: %v, %v", entries, err)
	}
}

func TestSessionListGivesScriptsTheVersionForChangingFavorites(t *testing.T) {
	hosted := startTestRuntime(t, "http://127.0.0.1:1")
	connection := observePTYRuntime(t, hosted.remote)
	created, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	env := terminalTestEnvironment(t, map[string]string{
		"FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token,
	})
	binary := standaloneBinary(t)
	type row struct {
		ID                 string `json:"id"`
		Favorite           bool   `json:"favorite"`
		PreferencesVersion string `json:"preferencesVersion"`
	}
	list := func() row {
		t.Helper()
		page := decodeCommandJSON[struct {
			Items []row `json:"items"`
		}](t, runTestBinary(t, binary, env, "sessions", "ls", "--json"), "session catalog")
		if len(page.Items) != 1 || page.Items[0].ID != created.ID {
			t.Fatalf("session catalog = %+v", page)
		}
		return page.Items[0]
	}
	first := list()
	if first.Favorite || first.PreferencesVersion != created.Preferences.Version {
		t.Fatalf("initial preferences = %+v, want %+v", first, created.Preferences)
	}
	saved := decodeCommandJSON[row](t, runTestBinary(t, binary, env, "sessions", "favorite", first.ID, "on", "--preferences-version", first.PreferencesVersion), "pinned session")
	if !saved.Favorite || saved.PreferencesVersion == first.PreferencesVersion || saved != list() {
		t.Fatalf("pin was not reflected in the catalog: %+v", saved)
	}
	stale := exec.CommandContext(t.Context(), binary, "sessions", "favorite", first.ID, "off", "--preferences-version", first.PreferencesVersion)
	stale.Env = env
	output, err := stale.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 1 || len(output) != 0 || list() != saved {
		t.Fatalf("stale unpin = %v, stdout = %q", err, output)
	}
}

func isolatedProductHome(t *testing.T, environment []string, ambient string) string {
	t.Helper()
	for _, entry := range environment {
		if value, found := strings.CutPrefix(entry, "FLAME_HOME="); found {
			if value == "" || value == ambient {
				break
			}
			return value
		}
	}
	t.Fatal("test process did not acquire an isolated product home")
	return ""
}

func decodeCommandJSON[T any](t *testing.T, output []byte, what string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(output, &value); err != nil {
		t.Fatalf("decode %s: %v\n%s", what, err, output)
	}
	return value
}

func runTestBinary(t *testing.T, binary string, environment []string, arguments ...string) []byte {
	t.Helper()
	command := exec.CommandContext(t.Context(), binary, arguments...)
	command.Env = environment
	var diagnostics bytes.Buffer
	command.Stderr = &diagnostics
	output, err := command.Output()
	if err != nil {
		t.Fatalf("run %s: %v\n%s\n%s", strings.Join(arguments, " "), err, output, diagnostics.String())
	}
	if diagnostics.Len() > 0 {
		t.Logf("flame diagnostics:\n%s", diagnostics.String())
	}
	return output
}

func TestHeadlessBinaryReportsEachSignalOnceWithItsExitStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix signal exit semantics")
	}
	binary := standaloneBinary(t)
	for _, test := range []struct {
		name   string
		signal os.Signal
		want   int
	}{
		{name: "SIGINT", signal: os.Interrupt, want: 130},
		{name: "SIGTERM", signal: syscall.SIGTERM, want: 143},
	} {
		t.Run(test.name, func(t *testing.T) {
			requireHeadlessSignalExit(t, binary, test.signal, test.want, "received "+test.name)
		})
	}
}

func requireHeadlessSignalExit(t *testing.T, binary string, signal os.Signal, status int, diagnostic string) {
	t.Helper()
	provider, ready := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	var diagnostics bytes.Buffer
	command := exec.CommandContext(t.Context(), binary, "--workspace", hosted.workspace, "run", "--json", "--approve-all", "wait for signal")
	command.Env = terminalTestEnvironment(t, map[string]string{"FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token})
	command.Stdout = io.Discard
	command.Stderr = &diagnostics
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- command.Wait() }()
	waiting := true
	t.Cleanup(func() {
		if waiting {
			_ = command.Process.Kill()
			<-waited
		}
	})
	select {
	case <-ready:
	case err := <-waited:
		waiting = false
		t.Fatalf("process exited before the model call: %v\nstderr:\n%s", err, diagnostics.String())
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for headless run to start")
	}
	if err := command.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-waited:
		waiting = false
		exit, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exit.ExitCode() != status {
			t.Fatalf("signal exit = %v, want code %d\nstderr:\n%s", err, status, diagnostics.String())
		}
		if output := diagnostics.String(); strings.Count(output, diagnostic) != 1 {
			t.Fatalf("want one %q diagnostic, stderr:\n%s", diagnostic, output)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("headless run did not stop after signal")
	}
}

// The program under test sees only the terminal that its case describes. A host
// terminal announces itself in variables that no list of exclusions can complete.
func terminalTestEnvironment(t *testing.T, overrides map[string]string) []string {
	t.Helper()
	values := map[string]string{"TERM": "xterm-256color", "FLAME_HOME": disttest.TempDirectory(t)}
	for _, name := range []string{
		"PATH", "SHELL", "USER", "TMPDIR", "TMP", "TEMP", "SystemRoot", "ComSpec", "PATHEXT",
		disttest.DirectoryVariable,
	} {
		if value, ok := os.LookupEnv(name); ok {
			values[name] = value
		}
	}
	maps.Copy(values, overrides)
	values["HOME"], values["USERPROFILE"] = t.TempDir(), t.TempDir()
	environment := make([]string, 0, len(values))
	for name, value := range values {
		environment = append(environment, name+"="+value)
	}
	return environment
}

type hostedTestRuntime struct {
	remote    runtimeclient.RemoteConfig
	workspace string
}

func startTestRuntime(t *testing.T, providerURL string) hostedTestRuntime {
	t.Helper()
	workspace := t.TempDir()
	remote := runtimefixture.StartService(t, workspace, terminalTestEnvironment(t, map[string]string{
		"FLAME_PROVIDER": "deepseek", "FLAME_MODEL": "deepseek-flash",
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": providerURL,
	}))
	return hostedTestRuntime{remote: remote.RemoteConfig, workspace: workspace}
}
