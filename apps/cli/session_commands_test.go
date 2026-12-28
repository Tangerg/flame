package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestRenameReportsItsOwnCommitWhenAnotherClientRenamesAgain(t *testing.T) {
	hosted := startTestRuntime(t, "http://127.0.0.1:1")
	connection := observePTYRuntime(t, hosted.remote)
	created, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(hosted.remote.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	const submitted, later = "Original edit", "Next edit"
	commits := make(chan protocol.Session, 1)
	proxy := httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) },
		// The second client commits before the first one receives its reply.
		ModifyResponse: func(response *http.Response) error {
			if response.Request.Header.Get("X-Method") != "sessions.update" {
				return nil
			}
			ctx := response.Request.Context()
			first, err := connection.ReadSessionInfo(ctx, created.ID)
			if err != nil {
				return err
			}
			if first.Title != submitted {
				return fmt.Errorf("first title = %q, want %q", first.Title, submitted)
			}
			if _, err := connection.UpdateSession(ctx, conversation.UpdateSession{
				SessionID: first.ID, Version: first.Version, Title: new(later),
			}); err != nil {
				return err
			}
			select {
			case commits <- first.Session:
				return nil
			default:
				return errors.New("rename submitted twice")
			}
		},
	}
	server := httptest.NewServer(&proxy)
	defer server.Close()
	env := terminalTestEnvironment(t, map[string]string{
		"FLAME_CLI_RUNTIME_ENDPOINT": server.URL, "FLAME_RUNTIME_TOKEN": hosted.remote.Token,
	})
	output := runTestBinary(t, standaloneBinary(t), env, "sessions", "rename", created.ID, submitted, "--version", created.Version)
	select {
	case first := <-commits:
		if want := fmt.Sprintf("%s\t%s\t%s\n", first.ID, first.Version, submitted); string(output) != want {
			t.Fatalf("rename printed %q, want %q", output, want)
		}
		current, err := connection.ReadSessionInfo(t.Context(), created.ID)
		if err != nil || current.Title != later || current.Version == first.Version {
			t.Fatalf("second edit = %+v, %v", current, err)
		}
	default:
		t.Fatal("rename did not reach Runtime")
	}
}

func TestSessionListMatchesTheResolvedWorkspace(t *testing.T) {
	hosted := startTestRuntime(t, "http://127.0.0.1:1")
	init := exec.CommandContext(t.Context(), "git", "-C", hosted.workspace, "init", "--quiet", "--template=")
	init.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	if output, err := init.CombinedOutput(); err != nil {
		t.Fatalf("initialize test workspace: %v: %s", err, output)
	}
	connection := observePTYRuntime(t, hosted.remote)
	created, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.CreateSession(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	env := terminalTestEnvironment(t, map[string]string{
		"FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token,
	})
	path := hosted.workspace + string(filepath.Separator) + "."
	output := runTestBinary(t, standaloneBinary(t), env, "sessions", "ls", "--workspace", path, "--json")
	page := decodeCommandJSON[struct {
		Items []struct {
			ID        string `json:"id"`
			Workspace struct {
				ID           string `json:"id"`
				RepositoryID string `json:"repositoryId"`
				Path         string `json:"path"`
			} `json:"workspace"`
		} `json:"items"`
	}](t, output, "filtered session catalog")
	if len(page.Items) != 1 || page.Items[0].ID != created.ID {
		t.Fatalf("session catalog for %q = %+v, want only %q", path, page.Items, created.ID)
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	if bound := page.Items[0].Workspace; bound.ID != created.WorkspaceID || bound.RepositoryID != bound.ID || bound.Path != canonical {
		t.Fatalf("session workspace = %+v, want repository %q at %q", bound, created.WorkspaceID, canonical)
	}
}

func TestSessionListGivesScriptsTheVersionForChangingFavorites(t *testing.T) {
	hosted := startTestRuntime(t, "http://127.0.0.1:1")
	connection := observePTYRuntime(t, hosted.remote)
	created, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	info, err := connection.ReadSessionInfo(t.Context(), created.ID)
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
	if first.Favorite || first.PreferencesVersion != info.Preferences.Version {
		t.Fatalf("initial preferences = %+v, want %+v", first, info.Preferences)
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

func TestSessionListReportsCommittedModelDefaults(t *testing.T) {
	hosted := startTestRuntime(t, "http://127.0.0.1:1")
	connection := observePTYRuntime(t, hosted.remote)
	ctx := t.Context()
	created, err := connection.CreateSession(ctx, hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	info, err := connection.ReadSessionInfo(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	model := protocol.SessionModel{Provider: "deepseek", Model: "deepseek-v4-pro"}
	saved, err := connection.SetSessionDefaults(ctx, protocol.SetSessionDefaultsRequest{
		SessionID: created.ID, Version: info.Defaults.Version, Model: protocol.Set(model), MaxModelCalls: protocol.Set(int64(7)),
	})
	if err != nil {
		t.Fatal(err)
	}
	env := terminalTestEnvironment(t, map[string]string{
		"FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token,
	})
	page := decodeCommandJSON[struct {
		Items []struct {
			ID                   string `json:"id"`
			Provider             string `json:"provider"`
			Model                string `json:"model"`
			DefaultsVersion      string `json:"defaultsVersion"`
			DefaultMaxModelCalls int64  `json:"defaultMaxModelCalls"`
		} `json:"items"`
	}](t, runTestBinary(t, standaloneBinary(t), env, "sessions", "ls", "--json"), "session catalog")
	if len(page.Items) != 1 {
		t.Fatalf("sessions: %+v", page)
	}
	row := page.Items[0]
	if row.ID != created.ID || row.Provider != model.Provider || row.Model != model.Model ||
		row.DefaultsVersion != saved.Version || row.DefaultMaxModelCalls != saved.MaxModelCalls {
		t.Fatalf("listed defaults: %+v, want %+v", row, saved)
	}
}
