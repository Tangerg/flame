package bootstrap

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestInstalledCodeIntelligenceFollowsTheDirectoryAtTheWorkspacePath(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls is not installed")
	}
	call := chat.ToolCall{ID: "symbols", Name: "codeintel_lsp", Arguments: `{"operation":"document_symbols","path":"main.go"}`}
	var observed atomic.Value
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if result := toolResultNamed(request, call.Name); result != nil {
			text, _ := result.Output.Text()
			if result.IsError {
				return nil, errors.New(text)
			}
			observed.Store(text)
			return completedTextResponse("listed"), nil
		}
		return toolCallResponse(deferredToolCall(request, "discover", call)), nil
	})}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "codeintel"))
	r.awaitTools(installed.ID, onlyTool(call.Name))

	root := filepath.Join(cfg.defaultWorkspacePath, "project")
	symbols := func(name string) string {
		t.Helper()
		if err := os.Mkdir(root, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/workspace\n\ngo 1.23\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc "+name+"() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			WorkspaceID: testWorkspaceID(t, r.api, root), Title: name,
		}}, fixtureCommandKey("session-"+name)).(*protocol.SessionInfo)

		observed.Store("")
		runID := r.runText(session.ID, "List the document symbols.", fixtureCommandKey("symbols-"+name))
		text := observed.Load().(string)
		if !strings.Contains(text, name) {
			t.Fatalf("Run %s in %s returned symbols %q", runID, name, text)
		}
		return text
	}
	symbols("FirstProject")
	if err := os.Rename(root, filepath.Join(cfg.defaultWorkspacePath, "original")); err != nil {
		t.Fatal(err)
	}
	if text := symbols("SecondProject"); strings.Contains(text, "FirstProject") {
		t.Fatalf("symbols leaked from the moved workspace: %q", text)
	}
}

func TestInstalledCodeIntelligenceFormatsThroughTheRuntimeFileOwner(t *testing.T) {
	var target, observed atomic.Value
	target.Store("active.json")
	observed.Store("")
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		read := false
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult == nil {
					continue
				}
				switch part.ToolResult.Name {
				case "read":
					read = true
				case "edit":
					text, _ := part.ToolResult.Output.Text()
					observed.Store(text)
					return completedTextResponse("edit completed"), nil
				}
			}
		}
		call := chat.ToolCall{ID: "read-source", Name: "read", Arguments: `{"path":"` + target.Load().(string) + `"}`}
		if read {
			call = chat.ToolCall{ID: "edit-source", Name: "edit", Arguments: `{"path":"` + target.Load().(string) + `","old_string":"1","new_string":"2"}`}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: model}
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "codeintel"))
	r.awaitTools(installed.ID, onlyTool("codeintel_lsp"))
	runEdit := func(name string) string {
		t.Helper()
		target.Store(name)
		path := filepath.Join(cfg.defaultWorkspacePath, name)
		if err := os.WriteFile(path, []byte(`{"value":1}`), 0o600); err != nil {
			t.Fatal(err)
		}
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: name}}, fixtureCommandKey("session-"+name)).(*protocol.SessionInfo)
		runID := r.runText(session.ID, "Change the value.", fixtureCommandKey("run-"+name))
		run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("edit outcome: %+v", run)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	if content := runEdit("active.json"); content != "{\n  \"value\": 2\n}\n" {
		t.Fatalf("selected formatter: %q, result: %s", content, observed.Load())
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-codeintel"))
	if content := runEdit("disabled.json"); content != `{"value":2}` {
		t.Fatalf("disabled plugin still formatted: %q", content)
	}
	if !strings.Contains(observed.Load().(string), "Unavailable:") {
		t.Fatalf("selected unavailable plugin was hidden: %s", observed.Load())
	}
}
