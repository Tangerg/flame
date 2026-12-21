package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
)

func TestQuestionContractRejectsInvalidFieldsAndPersistsExplicitSkips(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := chat.ModelFunc(questionContractScript)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model), home)
	options := runCommandOptions(host.Endpoint(), acceptedCommandKey)

	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "ask for the contract"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "question ready")
	pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("pending = %+v, %v", pending, err)
	}
	question := pending.Data[0]
	fields := question.Options.Fields
	if len(fields) != 3 || fields[0].Kind != protocol.FieldText || fields[1].Kind != protocol.FieldSingle || fields[2].Kind != protocol.FieldMulti || len(fields[1].Choices) != 2 || len(fields[2].Choices) != 2 || fields[2].Choices[0].Label != "unit" || !fields[2].AllowCustom {
		t.Fatalf("invalid question fields: %+v", fields)
	}
	first, second, third := fields[0].ID, fields[1].ID, fields[2].ID
	choice := fields[2].Choices[0].ID
	requestFor := func(values ...protocol.Value) protocol.RespondRunRequest {
		request := decision(question, protocol.DecisionAnswer)
		request.Answers[0].Values = values
		return request
	}
	for index, values := range [][]protocol.Value{
		{{FieldID: first}},
		{{FieldID: first}, {FieldID: first}, {FieldID: third}},
		{{FieldID: first, Text: new(" ")}, {FieldID: second}, {FieldID: third}},
		{{FieldID: first}, {FieldID: second, ChoiceIDs: []string{fields[1].Choices[0].ID, fields[1].Choices[1].ID}}, {FieldID: third}},
		{{FieldID: first}, {FieldID: second, ChoiceID: "linux"}, {FieldID: third}},
		{{FieldID: first}, {FieldID: second}, {FieldID: third, ChoiceIDs: []string{"unknown"}}},
		{{FieldID: first}, {FieldID: second}, {FieldID: third, ChoiceIDs: []string{choice, choice}}},
		{{FieldID: first}, {FieldID: second}, {FieldID: third, ChoiceIDs: []string{}, CustomText: new("custom ")}},
	} {
		options.IdempotencyKey = fixtureCommandKey(fmt.Sprintf("invalid-question-%d", index))
		result := host.Endpoint().Invoke(ctx, delivery.RunsRespond, requestFor(values...), options)
		if !errors.Is(result.Failure, protocol.ErrAnswerInvalid) {
			t.Fatalf("invalid field %d: got %v, want answer_invalid", index, result.Failure)
		}
	}
	accepted := []protocol.Value{{FieldID: first}, {FieldID: second}, {FieldID: third, ChoiceIDs: []string{choice}, CustomText: new("custom, one")}}
	options.IdempotencyKey = fixtureCommandKey("accept-question-skips")
	watch := observeBefore(t, ctx, api, session.ID)
	watch.rootID = started.RunID
	result := host.Endpoint().Invoke(ctx, delivery.RunsRespond, requestFor(accepted...), options)
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	resolutions := result.Value.(*protocol.Responded).Resolutions
	if len(resolutions) != 1 || resolutions[0].RequestID != question.ID || !reflect.DeepEqual(resolutions[0].Values, accepted) {
		t.Fatalf("resolved answers: %+v", resolutions)
	}
	assertQuestion := func(items []protocol.Item) {
		t.Helper()
		for _, item := range items {
			if item.Kind == protocol.ItemQuestion && item.State == protocol.ItemSettled && len(item.Body.Decisions) == 1 && reflect.DeepEqual(item.Body.Decisions[0].Values, accepted) {
				return
			}
		}
		t.Fatalf("committed answer lost explicit skips: %+v", items)
	}
	complete := awaitBoundary(t, watch, "question resolved")
	if last := complete.Info.Current.Latest; last == nil || last.Outcome == nil || last.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("model did not accept selected values: %+v", last)
	}
	assertQuestion(complete.Items.Data)
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	restarted, cold := buildProtocolRuntime(t, protocolRuntimeConfig(t, reopened, model), home)
	assertItems := func(key protocol.SessionKey, runID string) {
		t.Helper()
		items, err := cold.query[*protocol.Page[protocol.Item]](ctx, "items.list", protocol.ListItemsRequest{SessionKey: key, RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		assertQuestion(items.Data)
	}
	assertItems(started.SessionKey, started.RunID)
	exported, err := cold.exportArchive(ctx, session.ID)
	if err != nil || exported == nil {
		t.Fatalf("export = %+v, %v", exported, err)
	}
	imported, err := restoreArchive(ctx, restarted.Endpoint(), *exported)
	if err != nil {
		t.Fatal(err)
	}
	assertItems(imported.Session.Key(), "")
}

// questionContractScript asks one text, one single-choice and one multi-select
// question, then finishes once the answer kept the literal custom value.
func questionContractScript(_ context.Context, request *chat.Request) (*chat.Response, error) {
	for _, message := range request.Messages {
		for _, part := range message.Parts {
			if part.ToolResult == nil {
				continue
			}
			if len(part.ToolResult.Output.Content) != 1 || !strings.Contains(part.ToolResult.Output.Content[0].Text, "custom, one") {
				return nil, errors.New("question result changed the literal custom value")
			}
			if strings.Count(part.ToolResult.Output.Content[0].Text, "skipped") != 2 {
				return nil, errors.New("question result omitted explicit skips")
			}
			message := chat.NewAssistantMessage(chat.NewTextPart("completed"))
			return chat.NewResponse(&message, chat.FinishReasonStop, &chat.ResponseMetadata{Model: "claude-test"})
		}
	}
	message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
		ID: "contract_question", Name: "ask_user", Arguments: `{"questions":[{"question":"Context"},{"question":"Platform","options":[{"label":"linux"},{"label":"darwin"}]},{"question":"Checks","options":[{"label":"unit"},{"label":"integration"}],"multi_select":true}]}`,
	}))
	return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test"})
}

func TestQuestionsBeyondOneAnswerBatchFinishInCompleteRounds(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	model := chat.ModelFunc(func(_ context.Context, req *chat.Request) (*chat.Response, error) {
		completed := 0
		for _, message := range req.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil {
					if part.ToolResult.IsError {
						return nil, fmt.Errorf("question %d was rejected", completed)
					}
					completed++
				}
			}
		}
		if completed != 0 {
			if completed != protocol.MaxAnswerBatch+1 {
				return nil, fmt.Errorf("only %d questions reached the model", completed)
			}
			return completedTextResponse("all decisions received"), nil
		}
		parts := make([]chat.Part, 0, protocol.MaxAnswerBatch+1)
		for i := range protocol.MaxAnswerBatch + 1 {
			parts = append(parts, chat.NewToolCallPart(chat.ToolCall{ID: fmt.Sprintf("review_%d", i), Name: "ask_user", Arguments: fmt.Sprintf(`{"questions":[{"question":"Proceed with %d?"}]}`, i)}))
		}
		message := chat.NewAssistantMessage(parts...)
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test"})
	})
	_, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "ask for independent decisions"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for {
		state := awaitBoundary(t, events, "question round").Info.Current
		if state.Active == nil {
			if len(seen) != protocol.MaxAnswerBatch+1 || state.Latest == nil || state.Latest.ID != started.RunID || state.Latest.Outcome == nil || state.Latest.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("finished after %d answers: %+v", len(seen), state.Latest)
			}
			break
		}
		set, err := api.query[*protocol.AnswerSet](ctx, "requests.openSet", protocol.OpenSetRequest{SessionKey: started.SessionKey, RootRunID: started.RunID})
		if err != nil || set.Condition == "" || set.RequiredCount != len(set.Requests) || set.RequiredCount == 0 || set.RequiredCount > protocol.MaxAnswerBatch {
			t.Fatalf("unanswerable checkpoint: %+v %v", set, err)
		}
		reply := protocol.RespondRunRequest{SessionKey: started.SessionKey, RootRunID: started.RunID, Condition: set.Condition}
		for _, request := range set.Requests {
			if seen[request.ID] || len(seen) > protocol.MaxAnswerBatch {
				t.Fatalf("unexpected question %s after %d answers", request.ID, len(seen))
			}
			seen[request.ID] = true
			reply.Answers = append(reply.Answers, replyTo(request, "accepted").Answers...)
		}
		_, events, err = api.respondObserved(ctx, reply)
		if err != nil {
			t.Fatal(err)
		}
	}
}
