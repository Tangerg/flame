package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

// Withdrawing the Plan provider must not trap a Session in read-only access.
// Only the user's own answer lifts the restriction.
func TestUserCanEndPlanModeWithoutAPlanProvider(t *testing.T) {
	const (
		enterRequest = "Look into the upload first."
		leaveRequest = "Now change it."
	)
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("Plan mode"), nil
		}
		last := ""
		for _, message := range request.Messages {
			for _, input := range []string{enterRequest, leaveRequest} {
				if message.Role == chat.RoleUser && strings.Contains(message.Text(), input) {
					last = input
				}
			}
		}
		if last == enterRequest {
			return nextScriptedCall(request, "Investigating.", chat.ToolCall{ID: "enter", Name: string(builtin.EnterPlanMode), Arguments: `{}`})
		}
		asked := 0
		for _, result := range clonedToolResults(request.Messages) {
			if result.Name == string(builtin.ExitPlanMode) {
				asked++
			}
		}
		if asked == 2 {
			return completedTextResponse("Ready to change it."), nil
		}
		return toolCallResponse(chat.ToolCall{ID: fmt.Sprintf("leave-%d", asked), Name: string(builtin.ExitPlanMode), Arguments: `{}`}), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	plans := activateWorkflow(r, filepath.Join(firstPartyPackages, "plans"), "absent-plan", planworkflow.Reference, "plan-workflow")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("plan-session")).(*protocol.SessionInfo)
	r.runText(session.ID, enterRequest, fixtureCommandKey("enter-plan"))
	readOnly := func() bool { return reviewedMode(t, r.api, session.ID).PlanOnly }
	if !readOnly() {
		t.Fatal("the agent did not enter Plan mode")
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(plans.ID, false), fixtureCommandKey("withdraw-plans"))

	runID := r.runText(session.ID, leaveRequest, fixtureCommandKey("leave-plan"))
	question := r.pendingRequest(runID, protocol.RequestQuestion)
	if len(question.Options.Fields) != 1 || len(question.Options.Fields[0].Choices) != 2 {
		t.Fatalf("the user was not asked to end Plan mode: %+v", question)
	}
	choices := question.Options.Fields[0].Choices
	r.respond(replyTo(question, choices[1].Label), fixtureCommandKey("stay"))
	if !readOnly() {
		t.Fatal("declining ended Plan mode")
	}
	r.respond(replyTo(r.pendingRequest(runID, protocol.RequestQuestion), choices[0].Label), fixtureCommandKey("leave"))
	if readOnly() {
		t.Fatal("the user could not end Plan mode")
	}
}

// An archive carries the Plan its Session had. The destination needs neither
// the author's installation to restore it nor its permission to replace it.
func TestRestoredPlanContinuesWithTheDestinationProvider(t *testing.T) {
	var steps string
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if !slices.ContainsFunc(request.Messages, func(message chat.Message) bool { return message.Role == chat.RoleUser }) || len(request.Tools) == 0 {
			return completedTextResponse("Archived plan"), nil
		}
		return nextScriptedCall(request, "The plan is recorded.", chat.ToolCall{ID: "plan-" + steps, Name: string(builtin.SetPlan),
			Arguments: fmt.Sprintf(`{"steps":[{"description":%q,"status":"pending"}]}`, steps)})
	})})
	if err != nil {
		t.Fatal(err)
	}
	open := func() (*poMCPRuntime, *installedFixture) {
		cfg := testRuntimeConfigAt(t, disttest.TempDirectory(t), disttest.TempDirectory(t))
		cfg.modelProviders = testChatResolver(client)
		r := poMCPOpen(t, cfg)
		return r, activateWorkflow(r, filepath.Join(firstPartyPackages, "plans"), "archived-plan", planworkflow.Reference, "plan-workflow")
	}
	origin, author := open()
	session := origin.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("archived-session")).(*protocol.SessionInfo)
	steps = "measure"
	origin.runText(session.ID, "Record the first plan.", fixtureCommandKey("first-plan"))
	archive, err := origin.api.exportArchive(t.Context(), session.ID)
	if err != nil || archive.Plan == nil || archive.Plan.Author.InstallationID != author.ID {
		t.Fatalf("the archive has no authored plan: %+v, %v", archive, err)
	}

	destination, local := open()
	if _, err := restoreArchive(t.Context(), destination.Endpoint(), *archive); err != nil {
		t.Fatalf("restore a session whose plan was authored elsewhere: %v", err)
	}
	readPlan := func() *protocol.Plan {
		t.Helper()
		info := destination.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: session.ID}, "").(*protocol.SessionInfo)
		return destination.must("plans.get", protocol.GetPlanRequest{SessionKey: info.Key()}, "").(*protocol.Plan)
	}
	restored := readPlan()
	if restored == nil || restored.Author != archive.Plan.Author || !slices.Equal(restored.Steps, archive.Plan.Steps) {
		t.Fatalf("restored plan = %+v, want %+v", restored, archive.Plan)
	}
	steps = "deliver"
	destination.runText(session.ID, "Record the second plan.", fixtureCommandKey("second-plan"))
	revised := readPlan()
	if revised == nil || revised.Author.InstallationID != local.ID || len(revised.Steps) != 1 || revised.Steps[0].Description != "deliver" {
		t.Fatalf("the destination could not replace the restored plan: %+v", revised)
	}
}
