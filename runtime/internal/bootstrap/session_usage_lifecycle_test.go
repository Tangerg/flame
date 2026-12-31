package bootstrap

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

func TestProtocolSessionUsageKeepsCompleteProviderModelIdentities(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, stores := openProtocolRuntime(t, newReplyStub("unused"))
	endpoint := host.Endpoint()
	options := protocol.CommandOptions{}
	created := endpoint.Invoke(t.Context(), delivery.SessionsCreate, protocol.CreateSessionRequest{}, protocol.CommandOptions{IdempotencyKey: "usage-test-create-session"})
	if created.Failure != nil {
		t.Fatal(created.Failure)
	}
	session := created.Value.(*protocol.SessionInfo)
	sessionID := session.ID
	model := strings.Repeat("模", flamemodel.MaximumIdentityCharacters)
	providers := []string{
		strings.Repeat("a", flamemodel.MaximumProviderIdentityCharacters),
		strings.Repeat("o", flamemodel.MaximumProviderIdentityCharacters),
	}
	now := time.Date(2026, 10, 11, 1, 0, 0, 0, time.UTC)
	for index, provider := range providers {
		request, err := chat.NewRequest(chat.NewUserMessage(chat.NewTextPart("captured")))
		if err != nil {
			t.Fatal(err)
		}
		request.Options.Model = "requested"
		sent, err := modelcall.ChatRequest(request)
		if err != nil {
			t.Fatal(err)
		}
		call := modelcall.Call{
			ID: fmt.Sprintf("usage_model_%d", index), Kind: modelcall.Chat, Use: flamemodel.Independent, Origin: extension.Human,
			Selection: testsupport.MustModelSelection(provider, "requested"), SessionID: testsupport.MustSessionID(sessionID), StartedAt: now,
		}
		if err := stores.ModelCalls.Start(t.Context(), call, sent); err != nil {
			t.Fatal(err)
		}
		request.Options.Model = "reused after dispatch"
		message := chat.NewAssistantMessage(chat.NewTextPart("known"))
		answer, err := modelcall.ChatResponse(&chat.Response{Message: &message, FinishReason: chat.FinishReasonStop, Metadata: &chat.ResponseMetadata{Model: model, Usage: &chat.Usage{InputTokens: 10}}})
		if err != nil {
			t.Fatal(err)
		}
		outcome := modelcall.Outcome{Response: &answer, FinishedAt: now}
		if index == 0 {
			outcome.Cost, err = modelcall.NewCost(0)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := stores.ModelCalls.Settle(t.Context(), call, outcome); err != nil {
			t.Fatal(err)
		}
		recorded, err := api.query[*protocol.ModelCall](t.Context(), delivery.ModelCallsGet, protocol.GetModelCallRequest{SessionKey: session.Key(), CallID: call.ID})
		if err != nil || recorded.ID != call.ID || recorded.Served != model || recorded.Request == nil {
			t.Fatalf("model call after its request was reused = %+v, %v", recorded, err)
		}
		original, err := endpoint.ReadContent(t.Context(), recorded.Request.Ref)
		doc, parseErr := framevalue.ParseJSON(original.Data)
		if err != nil || parseErr != nil || doc != sent.JSON() || protocol.ContentDigest(original.Data) != recorded.Request.SHA256 {
			t.Fatalf("the request was not fixed when it was sent: %s, %v", original.Data, err)
		}
	}
	report := func(request protocol.UsageReportRequest) *protocol.UsageReport {
		t.Helper()
		read := endpoint.Invoke(t.Context(), delivery.UsageReport, request, options)
		if read.Failure != nil {
			t.Fatal(read.Failure)
		}
		return read.Value.(*protocol.UsageReport)
	}
	query := protocol.UsageReportRequest{SessionID: sessionID, GroupBy: []protocol.UsageDimension{protocol.UsageProvider, protocol.UsageModel}}
	usage := report(query)
	want := protocol.UsageSummary{
		Calls: 2, Completed: 2, Reported: 2, Priced: 1,
		Tokens: &protocol.TokenUsage{Input: "20", Output: "0", CacheRead: "0", CacheWrite: "0", Reasoning: "0"},
		Cost:   &protocol.Money{Currency: "USD", Amount: "0"},
	}
	if !reflect.DeepEqual(usage.Totals, want) || len(usage.Data) != 2 {
		t.Fatalf("session usage = %+v, want %+v", usage, want)
	}
	for index, bucket := range usage.Data {
		if bucket.Provider != providers[index] || bucket.Model != model || bucket.Calls != 1 || bucket.Tokens == nil || bucket.Tokens.Input != "10" {
			t.Fatalf("model bucket lost its identity or contribution: %+v", bucket)
		}
	}
	query.SessionID = ""
	summary := report(query)
	if !reflect.DeepEqual(usage.Data, summary.Data) || !reflect.DeepEqual(usage.Totals, summary.Totals) {
		t.Fatalf("session and summary account for different calls: %+v / %+v", usage, summary)
	}
	if summary.Sessions != 1 || summary.Runs != 0 {
		t.Fatalf("Sessions and Runs of the calls = %+v", summary)
	}
	selected := report(protocol.UsageReportRequest{Provider: providers[0], Model: model})
	if len(selected.Data) != 0 || selected.Totals.Calls != 1 || selected.Sessions != 1 || selected.Runs != 0 || selected.Totals.Tokens == nil || selected.Totals.Tokens.Input != "10" {
		t.Fatalf("usage filtered by served model: %+v", selected)
	}
	if other := report(protocol.UsageReportRequest{Provider: providers[0], Model: "requested"}); other.Totals.Calls != 0 {
		t.Fatalf("charged both requested and served models: %+v", other)
	}
	query.Limit = new(1)
	first := report(query)
	if len(first.Data) != 1 || first.NextCursor == "" || !reflect.DeepEqual(first.Totals, summary.Totals) {
		t.Fatalf("first page: %+v", first)
	}
	query.Cursor, query.Limit = first.NextCursor, nil
	second := report(query)
	if len(second.Data) != 1 || second.NextCursor != "" || !second.Until.Equal(first.Until) || !reflect.DeepEqual(second.Totals, first.Totals) || !reflect.DeepEqual(append(first.Data, second.Data...), summary.Data) {
		t.Fatalf("continuation: %+v", second)
	}
	query.Zone = "America/Los_Angeles"
	if read := endpoint.Invoke(t.Context(), delivery.UsageReport, query, options); read.Failure == nil {
		t.Fatal("accepted a continuation with different filters")
	}
	query.Cursor = ""
	query.GroupBy = []protocol.UsageDimension{protocol.UsageDay, protocol.UsageUse, protocol.UsageSession}
	query.From = &now
	day := report(query)
	if len(day.Data) != 1 || day.Data[0].Day != "2026-10-10" || day.Data[0].SessionID != sessionID || day.Data[0].Use != protocol.ModelUseIndependent || !reflect.DeepEqual(day.Data[0].UsageSummary, want) {
		t.Fatalf("usage by day, purpose and Session: %+v", day)
	}
	query.From, query.Until = nil, &now
	if excluded := report(query); excluded.Totals != (protocol.UsageSummary{}) || len(excluded.Data) != 0 {
		t.Fatalf("exclusive upper bound: %+v", excluded)
	}
}

func TestUsageDaysAndContinuationsFollowTheSelectedCalls(t *testing.T) {
	cfg := testRuntimeConfig(t)
	runtime := poMCPOpen(t, cfg)
	ctx := t.Context()
	request, err := chat.NewRequest(chat.NewUserMessage(chat.NewTextPart("measure")))
	if err != nil {
		t.Fatal(err)
	}
	document, err := modelcall.ChatRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	start := func(id string, at time.Time) modelcall.Call {
		t.Helper()
		call := modelcall.Call{ID: id, Kind: modelcall.Chat, Use: flamemodel.Independent, Origin: extension.Human, Selection: testsupport.MustModelSelection("provider", "requested"), StartedAt: at}
		if err := cfg.stores.ModelCalls.Start(ctx, call, document); err != nil {
			t.Fatal(err)
		}
		return call
	}
	query := protocol.UsageReportRequest{Provider: "provider", Model: "requested", GroupBy: []protocol.UsageDimension{protocol.UsageDay}}
	report := func() *protocol.UsageReport {
		t.Helper()
		return runtime.must(delivery.UsageReport, query, "").(*protocol.UsageReport)
	}

	// The first midnight in Los Angeles is still on standard time.
	// The following day begins 23 hours later.
	midnight := time.Date(2024, time.March, 10, 8, 0, 0, 0, time.UTC)
	next := midnight.Add(23 * time.Hour)
	first := start("before", midnight.Add(-time.Nanosecond))
	second := start("at", midnight)
	start("late", next.Add(-time.Nanosecond))
	start("after", next)
	query.Zone = "America/Los_Angeles"
	page := report()
	if len(page.Data) != 3 ||
		page.Data[0].Day != "2024-03-09" || page.Data[0].Calls != 1 ||
		page.Data[1].Day != "2024-03-10" || page.Data[1].Calls != 2 ||
		page.Data[2].Day != "2024-03-11" || page.Data[2].Calls != 1 {
		t.Fatalf("days across clock change: %+v", page)
	}
	query.Limit = new(1)
	query.Cursor = report().NextCursor
	if query.Cursor == "" {
		t.Fatal("missing usage continuation")
	}
	if err := cfg.stores.ModelCalls.Settle(ctx, first, modelcall.Outcome{FailureConfirmed: true, Failure: "refused", FinishedAt: midnight}); err != nil {
		t.Fatal(err)
	}
	runtime.mustFail(delivery.UsageReport, query, "", protocol.ErrCursorInvalid)
	query.Cursor = ""
	query.Cursor = report().NextCursor
	if page := report(); len(page.Data) != 1 || page.Data[0].Day != "2024-03-10" || page.Totals.Failed != 1 {
		t.Fatalf("unchanged continuation: %+v", page)
	}
	// Replacing one open call preserves every total and bucket.
	if err := cfg.stores.ModelCalls.Discard(ctx, second); err != nil {
		t.Fatal(err)
	}
	start("replacement", midnight)
	runtime.mustFail(delivery.UsageReport, query, "", protocol.ErrCursorInvalid)
}
