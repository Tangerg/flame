package bootstrap

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestRequestPagesFilterByOwnerAndOrderByNanosecondsThenItem(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	_, api, _ := openProtocolRuntime(t, chat.ModelFunc(questionContractScript))
	workspaceID := testWorkspaceID(t, api, home)
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	base := time.Now().UTC().Truncate(time.Second)
	var want []protocol.Request
	for _, delay := range []time.Duration{time.Millisecond + time.Nanosecond, time.Millisecond, time.Millisecond} {
		session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			WorkspaceID: workspaceID, Title: "Questions",
		}})
		if err != nil {
			t.Fatal(err)
		}
		_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Ask first."}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		waiting := awaitBoundary(t, events, "waiting for a question")
		if len(waiting.Requests) != 1 {
			t.Fatalf("expected one question, got %+v", waiting.Requests)
		}
		request := waiting.Requests[0]
		request.CreatedAt = base.Add(delay)
		if _, err := db.ExecContext(ctx, `UPDATE history_items SET occurred_at=? WHERE item_id=?`, request.CreatedAt.UnixNano(), request.ItemID); err != nil {
			t.Fatal(err)
		}
		want = append(want, request)
	}
	slices.SortFunc(want, func(a, b protocol.Request) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ItemID, b.ItemID))
	})
	all, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{PageQuery: protocol.PageQuery{Limit: new(len(want))}})
	if err != nil || all.NextCursor != "" || !reflect.DeepEqual(all.Data, want) {
		t.Fatalf("combined request page = %+v, %v, want %+v", all, err, want)
	}

	selected, other := want[0], want[1]
	bySession := protocol.ListRequestsRequest{
		SessionID: selected.SessionID, HistoryID: selected.HistoryID, Kind: selected.Kind,
	}
	current, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", bySession)
	if err != nil || current.NextCursor != "" || !reflect.DeepEqual(current.Data, []protocol.Request{selected}) {
		t.Fatalf("session request page = %+v, %v, want %+v", current, err, selected)
	}
	bySession.RootRunID = other.RootRunID
	empty, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", bySession)
	if err != nil || empty.NextCursor != "" || len(empty.Data) != 0 {
		t.Fatalf("another session's root matched: %+v, %v", empty, err)
	}
	foreign := protocol.GetRequestRequest{SessionKey: selected.SessionKey, RequestID: other.ID}
	if _, err := api.query[*protocol.Request](ctx, "requests.get", foreign); !errors.Is(err, protocol.ErrRequestClosed) {
		t.Fatalf("another session's request was visible: %v", err)
	}

	query := protocol.ListRequestsRequest{PageQuery: protocol.PageQuery{Limit: new(1)}}
	for i, request := range want {
		page, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", query)
		if err != nil || len(page.Data) != 1 || (page.NextCursor != "") != (i+1 < len(want)) {
			t.Fatalf("request page %d = %+v, %v", i, page, err)
		}
		got := page.Data[0]
		if got.ItemID != request.ItemID || !got.CreatedAt.Equal(request.CreatedAt) {
			t.Fatalf("request page %d = %s at %s, want %s at %s", i, got.ItemID, got.CreatedAt, request.ItemID, request.CreatedAt)
		}
		query.Cursor = page.NextCursor
	}
}

func TestQuestionContractRejectsInvalidFieldsAndKeepsSkipsAndRefusals(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := chat.ModelFunc(questionContractScript)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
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
	asked := pending.Data[0]
	if want := []question.Field{
		{Prompt: "Context", Kind: question.Text},
		{Prompt: "Platform", Kind: question.Single, Choices: []question.Choice{{Label: "linux"}, {Label: "darwin"}}, AllowCustom: true},
		{Prompt: "Checks", Kind: question.Multi, Choices: []question.Choice{{Label: "unit"}, {Label: "integration"}}, AllowCustom: true},
	}; !reflect.DeepEqual(asked.Options.Fields, want) {
		t.Fatalf("asked %+v, want %+v", asked.Options.Fields, want)
	}
	requestFor := func(values ...question.Value) protocol.RespondRunRequest {
		request := decision(asked, protocol.DecisionAnswer)
		request.Answers[0].Values = values
		return request
	}
	for index, values := range [][]question.Value{
		{{}},
		{{Text: " "}, {}, {}},
		{{}, {Chosen: []string{"linux", "darwin"}}, {}},
		{{}, {Chosen: []string{"linux"}, Text: "plan9"}, {}},
		{{}, {}, {Chosen: []string{"unknown"}}},
		{{}, {}, {Chosen: []string{"unit", "unit"}}},
	} {
		options.IdempotencyKey = fixtureCommandKey(fmt.Sprintf("invalid-question-%d", index))
		result := host.Endpoint().Invoke(ctx, delivery.RunsRespond, requestFor(values...), options)
		if !errors.Is(result.Failure, protocol.ErrAnswerInvalid) {
			t.Fatalf("invalid field %d: got %v, want answer_invalid", index, result.Failure)
		}
	}
	accepted := []question.Value{{}, {}, {Chosen: []string{"unit"}, Text: "custom, one"}}
	options.IdempotencyKey = fixtureCommandKey("accept-question-skips")
	watch := observeBefore(t, ctx, api, session.ID)
	watch.rootID = started.RunID
	result := host.Endpoint().Invoke(ctx, delivery.RunsRespond, requestFor(accepted...), options)
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	resolutions := result.Value.(*protocol.Responded).Resolutions
	if len(resolutions) != 1 || resolutions[0].RequestID != asked.ID || !reflect.DeepEqual(resolutions[0].Values, accepted) {
		t.Fatalf("resolved answers: %+v", resolutions)
	}
	awaitBoundary(t, watch, "the second question")
	following, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil || len(following.Data) != 1 {
		t.Fatalf("pending = %+v, %v", following, err)
	}
	_, events, err = api.respondObserved(ctx, decision(following.Data[0], protocol.DecisionDecline))
	if err != nil {
		t.Fatal(err)
	}
	assertAnswers := func(api *protocolFixture, key protocol.SessionKey, runID string) {
		t.Helper()
		items, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{SessionKey: key, RunID: runID, Order: protocol.ItemOrderAsc})
		if err != nil {
			t.Fatal(err)
		}
		type answer struct {
			decision protocol.AnswerDecision
			values   []question.Value
		}
		var recorded []answer
		for _, item := range items.Data {
			if item.Kind == protocol.ItemQuestion && item.State == protocol.ItemSettled && item.Body.Resolution != nil {
				recorded = append(recorded, answer{item.Body.Resolution.Decision, item.Body.Resolution.Values})
			}
		}
		if want := []answer{{protocol.DecisionAnswer, accepted}, {protocol.DecisionDecline, nil}}; !reflect.DeepEqual(recorded, want) {
			t.Fatalf("recorded answers = %+v, want %+v", recorded, want)
		}
	}
	complete := awaitBoundary(t, events, "questions resolved")
	if last := complete.Info.LastRoot; last == nil || last.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("model did not accept selected values: %+v", last)
	}
	assertAnswers(api, started.SessionKey, started.RunID)
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	restarted, cold := buildProtocolRuntime(t, protocolRuntimeConfig(t, reopened, model))
	assertAnswers(cold, started.SessionKey, started.RunID)
	exported, err := cold.exportArchive(ctx, session.ID)
	if err != nil || exported == nil {
		t.Fatalf("export = %+v, %v", exported, err)
	}
	imported, err := restoreArchive(ctx, restarted.Endpoint(), *exported)
	if err != nil {
		t.Fatal(err)
	}
	assertAnswers(cold, imported.Session.Key(), "")
}

// questionContractScript asks one text, one single-choice and one multi-select
// question, and then one alone. It finishes once the model has read the literal
// custom value, every skip and the refusal.
func questionContractScript(_ context.Context, request *chat.Request) (*chat.Response, error) {
	results := clonedToolResults(request.Messages)
	for index, want := range []struct {
		text  string
		skips int
	}{{"custom, one", 2}, {"declined", 0}} {
		if index == len(results) {
			break
		}
		if text, _ := results[index].Output.Text(); !strings.Contains(text, want.text) || strings.Count(text, "skipped") != want.skips {
			return nil, fmt.Errorf("the model read answer %d as %q", index+1, text)
		}
	}
	questions := `[{"question":"Context"},{"question":"Platform","options":[{"label":"linux"},{"label":"darwin"}]},{"question":"Checks","options":[{"label":"unit"},{"label":"integration"}],"multi_select":true}]`
	switch len(results) {
	case 1:
		questions = `[{"question":"Deadline"}]`
	case 2:
		return completedTextResponse("completed"), nil
	}
	return toolCallResponse(chat.ToolCall{ID: fmt.Sprintf("contract_question_%d", len(results)), Name: "ask_user", Arguments: `{"questions":` + questions + `}`}), nil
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
		view := awaitBoundary(t, events, "question round")
		if info := view.Info; info.ActiveRootID == "" {
			if len(seen) != protocol.MaxAnswerBatch+1 || info.LastRootID() != started.RunID || info.LastRoot.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("finished after %d answers: %+v", len(seen), info.LastRoot)
			}
			break
		}
		asked := view.Requests
		if len(asked) == 0 || len(asked) > protocol.MaxAnswerBatch || !asked[0].Answer.Allowed() || asked[0].RequiredCount != len(asked) {
			t.Fatalf("unanswerable checkpoint: %+v", asked)
		}
		root := shownRun(view, started.RunID)
		if view.Info.Activity != protocol.SessionStatusWaiting || root == nil || !root.Actions.Respond.Allowed() {
			t.Fatalf("questions without a waiting root: %q, %+v", view.Info.Activity, root)
		}
		reply := protocol.RespondRunRequest{SessionKey: started.SessionKey, RootRunID: started.RunID, Condition: asked[0].Answer.Condition}
		for _, request := range asked {
			if request.Answer != root.Actions.Respond {
				t.Fatalf("question %s and its root disagree on the answer condition", request.ID)
			}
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
