package bootstrap

import (
	"context"
	"errors"
	"iter"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/scope/core/chat"
)

func TestDispatchedUnknownModelCallInvalidatesRunTotalCost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	model := &knownThenUnknownModel{}
	cfg := protocolRuntimeConfig(t, stores, model)
	cfg.modelProviders = staticTestChatResolver{client: cfg.modelProviders.(staticTestChatResolver).client, pricing: func(string, string, *chat.Usage) (accounting.Cost, error) {
		return accounting.NewCost(.25)
	}}
	host, api := buildProtocolRuntime(t, cfg, home)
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
	sources, err := api.query[*protocol.Page[protocol.Trace]](ctx, "trajectory.list", protocol.ListTrajectoryRequest{SessionKey: session.Key(), Kind: "attempt"})
	if err != nil {
		t.Fatal(err)
	}
	usage, err := api.query[*protocol.UsageReport](ctx, "usage.report", protocol.UsageReportRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if model.calls != 2 || len(sources.Data) != 2 || usage.Totals.Coverage.Possible != 2 || usage.Totals.Coverage.Reported != 1 || usage.Totals.Coverage.Unpriced == 0 {
		t.Fatalf("expected one reported and one unknown physical call: calls=%d sources=%+v usage=%+v", model.calls, sources, usage)
	}
	if finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Failed {
		t.Fatalf("unknown provider outcome became success: %+v", finished.Run.Outcome)
	}
	if finished.Usage.Completeness != protocol.UsagePartial || finished.Usage.Input != "7" || finished.Usage.Output != "2" || finished.Usage.Cost != nil || finished.Steps != 2 {
		t.Fatalf("Run omitted dispatched unknown consumption: steps=%d usage=%+v", finished.Steps, finished.Usage)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var onlyModelSubtotals bool
	if err := db.QueryRowContext(ctx, `SELECT json_type(usage,'$.byModel') IS 'object' AND
        json_type(usage,'$.partial') IS 'true' AND json_remove(usage,'$.byModel','$.partial') = '{}' FROM runs WHERE run_id = ?`, started.RunID).Scan(&onlyModelSubtotals); err != nil || !onlyModelSubtotals {
		t.Fatalf("attributed Run did not store only model subtotals: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE runs SET usage = json_set(usage,'$.total',json_object()) WHERE run_id = ?`, started.RunID); err == nil {
		t.Fatal("SQLite accepted a second total for an attributed Run")
	}
	reopened, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
	restored, err := reader.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || restored.Usage.Completeness != protocol.UsagePartial || restored.Usage.Cost != nil || restored.Usage.Input != "7" || restored.Steps != 2 {
		t.Fatalf("restart changed committed consumption: %+v %v", restored, err)
	}
	t.Run("import unattributed reported zero", func(t *testing.T) {
		archive, err := reader.exportArchive(ctx, session.ID)
		if err != nil || archive == nil || len(archive.Runs) != 1 {
			t.Fatalf("export the completed Run: %v", err)
		}
		if archive.Runs[0].Usage.Completeness != protocol.UsagePartial {
			t.Fatal("export lost partial usage")
		}
		archive.Runs[0].Usage = protocol.TokenUsage{Input: "0", Output: "0", Reasoning: "0", CacheRead: "0", CacheWrite: "0", Cost: &protocol.Money{Currency: "USD", Amount: "0"}, Completeness: protocol.UsageComplete}
		review, err := previewArchive(ctx, reopened.Endpoint(), *archive, "")
		if err != nil || len(review.BlockedBy) != 1 || review.BlockedBy[0] != protocol.ErrEffectUnresolved.Error() {
			t.Fatalf("unresolved effects did not block replacement: %+v, %v", review, err)
		}
		if _, err := restoreArchive(ctx, reopened.Endpoint(), *archive); !errors.Is(err, protocol.ErrEffectUnresolved) {
			t.Fatalf("replace unresolved session: %v", err)
		}
		t.Setenv("FLAME_HOME", t.TempDir())
		destination, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
		if _, err := restoreArchive(ctx, destination.Endpoint(), *archive); err != nil {
			t.Fatal(err)
		}
		imported, err := reader.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, reader, started.RunID))
		if err != nil {
			t.Fatal(err)
		}
		usage := imported.Usage
		if usage.Completeness != protocol.UsageComplete || usage.Input != "0" || usage.Cost == nil || usage.Cost.Amount != "0" || usage.Cost.Currency != "USD" {
			t.Fatalf("imported aggregate zero: %+v", usage)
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
		ID: "read_goal_before_failure", Name: string(builtincontract.GetGoal), Arguments: `{}`,
	}))
	return &chat.Response{
		Message: &message, FinishReason: chat.FinishReasonToolCalls,
		Metadata: &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2}},
	}, nil
}

func (m *knownThenUnknownModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(m.Call(ctx, request))
}
