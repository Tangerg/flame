package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

// Two Projects that share one repository must not share what the agent learns or
// is told there, and neither may implicitly read the directory's older memories.
func TestProjectsInOneWorkspaceKeepInstructionsAndMemoryApart(t *testing.T) {
	const (
		directoryFact   = "directory release checklist"
		projectFact     = "payments vendor shortlist"
		pinnedFact      = "Use the payments triage matrix."
		instructions    = "Answer as the payments review lead."
		saveDirectory   = "remember " + directoryFact
		searchDirectory = "search the directory"
		workTask        = "remember " + projectFact
		otherTask       = "search what this project knows"
		recallTask      = "retrieve the vendor shortlist"
	)
	script := &projectMemoryScript{observations: make(map[string]memoryObservation)}
	model := delegateRestartModel{chat.ModelFunc(script.Call)}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	defer r.close()
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	server := new(installedServerKey(installed.ID, "memory"))
	r.poMCPTools(server, memoryToolsReady)

	payments := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Payments", Instructions: instructions}, fixtureCommandKey("payments")).(*protocol.Project)
	compliance := r.must(delivery.Name("projects.create"), protocol.CreateProjectRequest{Name: "Compliance"}, fixtureCommandKey("compliance")).(*protocol.Project)
	pinned := mustMemoryAdd(r, memoryAddRequest(r, installed.ID, testsupport.MemoryAddV3Input{
		Scope: testsupport.MemoryAddV3InputScopeProject, Project: &payments.ID, Content: pinnedFact,
	}), fixtureCommandKey("payments-note"))
	update := memoryRequest(r, installed.ID, testsupport.MemoryUpdateV3Method, testsupport.MemoryUpdateV3Input{
		Id: string(pinned.Id), ExpectedRevision: pinned.Revision, Pinned: new(true),
	})
	pluginOutput[testsupport.MemoryUpdateV3Output](r, update, fixtureCommandKey("pin-payments-note"))

	run := func(projectID, key, task string) {
		t.Helper()
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			Title: task, WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath), ProjectID: projectID,
		}}, fixtureCommandKey("session-"+key)).(*protocol.SessionInfo)
		r.runText(session.ID, task, fixtureCommandKey("start-"+key))
	}
	run("", fixtureCommandKey("directory-add"), saveDirectory)
	run(payments.ID, fixtureCommandKey("remember"), workTask)
	run(compliance.ID, fixtureCommandKey("isolated"), otherTask)
	run(payments.ID, fixtureCommandKey("recall"), recallTask)
	run("", fixtureCommandKey("directory-search"), searchDirectory)

	listed := func(input testsupport.MemoryListV3Input) []string {
		t.Helper()
		var contents []string
		for _, item := range readMemoryPage(r, installed.ID, input).Rows {
			contents = append(contents, item.Content)
		}
		return contents
	}
	if got := listed(testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeProject, Project: &payments.ID}); len(got) != 2 || !slices.Contains(got, projectFact) || !slices.Contains(got, pinnedFact) {
		t.Fatalf("Project memory = %v", got)
	}
	if got := listed(testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeProject, Cwd: cfg.defaultWorkspacePath}); !slices.Equal(got, []string{directoryFact}) {
		t.Fatalf("directory memory after Project work = %v", got)
	}

	script.mu.Lock()
	defer script.mu.Unlock()
	got := script.observations
	if system := got[workTask].system; !strings.Contains(system, instructions) || !strings.Contains(system, pinnedFact) {
		t.Fatalf("Project instructions or pinned memory missing from its Run: %q", system)
	}
	if other := got[otherTask]; strings.Contains(other.system, instructions) || strings.Contains(other.system, pinnedFact) || other.recalled != "" {
		t.Fatal("another Project's instructions or memory reached this Run")
	}
	if recalled := got[recallTask].recalled; !strings.Contains(recalled, projectFact) || strings.Contains(recalled, pinnedFact) || strings.Contains(recalled, directoryFact) {
		t.Fatalf("the original prompt received incorrect recall: %q", recalled)
	}
	if result := got[otherTask].output; result == "" || strings.Contains(result, projectFact) || strings.Contains(result, directoryFact) {
		t.Fatalf("Compliance search crossed memory targets: %s", result)
	}
	if !strings.Contains(got[saveDirectory].output, directoryFact) || !strings.Contains(got[workTask].output, projectFact) {
		t.Fatal("memory_add did not return the saved fact to its caller")
	}
	if result := got[searchDirectory].output; !strings.Contains(result, directoryFact) || strings.Contains(result, projectFact) || strings.Contains(result, pinnedFact) {
		t.Fatalf("directory search without an embedding role: %s", result)
	}
}

type memoryObservation struct {
	system, recalled, output string
}

type projectMemoryScript struct {
	mu           sync.Mutex
	observations map[string]memoryObservation
}

func (s *projectMemoryScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	var task, system, recalled string
	for _, message := range request.Messages {
		if message.Role == chat.RoleSystem {
			system = message.Text()
		}
		if message.Role == chat.RoleUser && task == "" {
			task, recalled, _ = strings.Cut(message.Text(), `<flame-context source="memory">`)
			task = strings.TrimSpace(task)
		}
	}
	observation := memoryObservation{system: system, recalled: recalled}
	if !strings.HasPrefix(task, "retrieve ") {
		call := chat.ToolCall{ID: "call", Name: "memory_search", Arguments: `{"query":"payments vendor shortlist directory release checklist"}`}
		if content, add := strings.CutPrefix(task, "remember "); add {
			call = chat.ToolCall{ID: "call", Name: "memory_add", Arguments: fmt.Sprintf(`{"scope":"project","content":%q}`, content)}
		}
		result := toolResultNamed(request, call.Name)
		if result == nil {
			if len(request.Tools) == 0 {
				return completedTextResponse("no tools"), nil
			}
			message := chat.NewAssistantMessage(chat.NewToolCallPart(deferredToolCall(request, "discover", call)))
			return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
		}
		encoded, err := json.Marshal(result.Output)
		if err != nil || result.IsError {
			return nil, fmt.Errorf("%s failed: %s: %v", call.Name, encoded, err)
		}
		observation.output = string(encoded)
	}
	s.mu.Lock()
	s.observations[task] = observation
	s.mu.Unlock()
	return completedTextResponse("done"), nil
}
