package bootstrap

import (
	"context"
	"errors"
	"iter"
	"testing"

	builtincontract "github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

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
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "known then unknown consumption"})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Read my Goal, then answer."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "unknown primary outcome")
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	sources, err := stores.ModelInvocations.ListSessionEndpoints(ctx, testsupport.MustSessionID(session.ID))
	if err != nil {
		t.Fatal(err)
	}
	usage, err := api.SessionUsage(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if model.calls != 2 || len(sources) != 2 || usage.Coverage.Calls != 2 || usage.Coverage.ReportedCalls != 1 || usage.Total.CostUSD != nil {
		t.Fatalf("expected one reported and one unknown physical call: calls=%d sources=%+v usage=%+v", model.calls, sources, usage)
	}
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Failed {
		t.Fatalf("unknown provider outcome became success: %+v", finished.Outcome)
	}
	if finished.Metrics.Usage == nil || finished.Metrics.Usage.InputTokens != 7 || finished.Metrics.Usage.OutputTokens != 2 || finished.Metrics.Usage.CostUSD != nil || finished.Metrics.Steps != 2 {
		t.Fatalf("Run omitted dispatched unknown consumption: steps=%d usage=%+v", finished.Metrics.Steps, finished.Metrics.Usage)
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
        json_remove(usage,'$.byModel') = '{}' FROM runs WHERE run_id = ?`, started.RunID).Scan(&onlyModelSubtotals); err != nil || !onlyModelSubtotals {
		t.Fatalf("attributed Run did not store only model subtotals: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE runs SET usage = json_set(usage,'$.total',json_object()) WHERE run_id = ?`, started.RunID); err == nil {
		t.Fatal("SQLite accepted a second total for an attributed Run")
	}
	reopened, reader := openProtocolRuntime(t, newReplyStub("unused"))
	defer reopened.Close()
	restored, err := reader.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || restored.Metrics.Usage == nil || restored.Metrics.Usage.CostUSD != nil || restored.Metrics.Usage.InputTokens != 7 || restored.Metrics.Steps != 2 {
		t.Fatalf("restart changed committed consumption: %+v %v", restored.Metrics, err)
	}
	t.Run("import unattributed reported zero", func(t *testing.T) {
		archive, err := reader.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
		if err != nil || archive.Artifact == nil || len(archive.Artifact.Runs) != 1 {
			t.Fatalf("export the completed Run: %v", err)
		}
		archive.Artifact.Runs[0].Metrics.Usage = &protocol.Usage{ModelUsage: protocol.ModelUsage{CostUSD: new(0.0)}}
		if _, err := reader.ImportSession(ctx, protocol.ImportSessionRequest{Artifact: *archive.Artifact}); err != nil {
			t.Fatal(err)
		}
		imported, err := reader.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
		if err != nil {
			t.Fatal(err)
		}
		usage := imported.Metrics.Usage
		if usage == nil || usage.ByModel != nil || usage.InputTokens != 0 || usage.CostUSD == nil || *usage.CostUSD != 0 {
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
		Output:   &chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls},
		Metadata: &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2}},
	}, nil
}

func (m *knownThenUnknownModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(m.Call(ctx, request))
}
