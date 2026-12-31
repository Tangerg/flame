package bootstrap

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

func TestRunUsageCountsTheCallWhoseAnswerWasLost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	model := &knownThenUnknownModel{}
	cfg := protocolRuntimeConfig(t, stores, model)
	cfg.modelProviders = scriptedProviders{model: model, facts: &catalog.Model{
		ID: cfg.defaultSelection.Model(), ToolCall: true, Pricing: catalog.PricingSchedule{{OutputPer1M: 125_000}},
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}}
	host, api := buildProtocolRuntime(t, cfg)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "known then unknown consumption"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Read my Goal, then answer."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "unknown primary outcome")
	finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Failed {
		t.Fatalf("a lost answer became success: %+v", finished.Run.Outcome)
	}
	report, err := api.query[*protocol.UsageReport](ctx, "usage.report", protocol.UsageReportRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	want := protocol.UsageSummary{
		Calls: 2, Completed: 1, Unknown: 1, Reported: 1, Priced: 1,
		Tokens: &protocol.TokenUsage{Input: "7", Output: "2", CacheRead: "0", CacheWrite: "0", Reasoning: "0"},
		Cost:   &protocol.Money{Currency: "USD", Amount: "0.25"},
	}
	if model.calls != 2 || !reflect.DeepEqual(finished.Run.Usage, want) || !reflect.DeepEqual(report.Totals, want) {
		t.Fatalf("after %d calls the Run used %+v and the report says %+v, want %+v", model.calls, finished.Run.Usage, report.Totals, want)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
	restored, err := reader.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || !reflect.DeepEqual(restored.Run.Usage, want) {
		t.Fatalf("restart changed what the Run used: %+v, %v", restored, err)
	}
	if finished.Run.ContextTokens != "7" || restored.Run.ContextTokens != "7" {
		t.Fatalf("lost answer displaced the last reported context: before %q, after restart %q", finished.Run.ContextTokens, restored.Run.ContextTokens)
	}
	t.Run("imported_Run_keeps_what_its_archive_says", func(t *testing.T) {
		archive, err := reader.exportArchive(ctx, session.ID)
		if err != nil || archive == nil || len(archive.Runs) != 1 || !reflect.DeepEqual(archive.Runs[0].Usage, want) {
			t.Fatalf("export the completed Run: %+v, %v", archive, err)
		}
		free := protocol.UsageSummary{
			Calls: 1, Completed: 1, Reported: 1, Priced: 1,
			Tokens: &protocol.TokenUsage{Input: "0", Output: "0", CacheRead: "0", CacheWrite: "0", Reasoning: "0"},
			Cost:   &protocol.Money{Currency: "USD", Amount: "0"},
		}
		archive.Runs[0].Usage = free
		archive.Runs[0].ContextTokens = ""
		if _, err := restoreArchive(ctx, reopened.Endpoint(), *archive); err != nil {
			t.Fatal(err)
		}
		replaced, err := reader.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, reader, started.RunID))
		if err != nil || !reflect.DeepEqual(replaced.Run.Usage, free) || replaced.Run.ContextTokens != "" || replaced.LocalCallsUsed != 0 {
			t.Fatalf("replaced Run inherited local calls: %+v, %v", replaced, err)
		}
		ledger, err := reader.query[*protocol.UsageReport](ctx, "usage.report", protocol.UsageReportRequest{SessionID: session.ID})
		if err != nil || !reflect.DeepEqual(ledger.Totals, want) {
			t.Fatalf("replacing history changed the original charge: %+v, %v", ledger, err)
		}
		t.Setenv("FLAME_HOME", t.TempDir())
		destination, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
		if _, err := restoreArchive(ctx, destination.Endpoint(), *archive); err != nil {
			t.Fatal(err)
		}
		imported, err := reader.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, reader, started.RunID))
		if err != nil || !reflect.DeepEqual(imported.Run.Usage, free) {
			t.Fatalf("imported usage = %+v, %v, want %+v", imported, err, free)
		}
	})
}

type knownThenUnknownModel struct{ calls int }

func (m *knownThenUnknownModel) Call(context.Context, *chat.Request) (*chat.Response, error) {
	m.calls++
	if m.calls > 1 {
		return nil, errors.New("response lost after provider dispatch")
	}
	message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
		ID: "read_goal_before_failure", Name: string(builtin.GetGoal), Arguments: `{}`,
	}))
	return &chat.Response{
		Message: &message, FinishReason: chat.FinishReasonToolCalls,
		Metadata: &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2}},
	}, nil
}
