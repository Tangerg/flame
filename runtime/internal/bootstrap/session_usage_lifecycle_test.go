package bootstrap

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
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
	sessionID := created.Value.(*protocol.SessionInfo).ID
	model := strings.Repeat("模", flamemodel.MaximumModelIdentityCharacters)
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
		captured, err := modelref.CaptureChatRequest(request)
		if err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprintf("usage_model_%d", index)
		invocation := modelref.EndpointInvocation{ID: "endpoint_" + id, Caller: framecall.Invocation{ID: id, Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeCall, Reference: id}}, Provider: provider, Model: "requested", SessionID: testsupport.MustSessionID(sessionID), StartedAt: now, Request: captured}
		if err := stores.ModelInvocations.StartEndpointInvocation(t.Context(), invocation, ""); err != nil {
			t.Fatal(err)
		}
		request.Options.Model = "reused after dispatch"
		message := chat.NewAssistantMessage(chat.NewTextPart("known"))
		response := &chat.Response{Message: &message, FinishReason: chat.FinishReasonStop, Metadata: &chat.ResponseMetadata{Model: model, Usage: &chat.Usage{InputTokens: 10}}}
		outcome := modelref.EndpointOutcome{Response: modelref.ChatEndpointResponse{Chat: response}, FinishedAt: now}
		if index == 0 {
			outcome.Cost, err = accounting.NewCost(0)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := stores.ModelInvocations.SettleEndpointInvocation(t.Context(), invocation, outcome); err != nil {
			t.Fatal(err)
		}
		physical, err := api.query[*protocol.Page[protocol.Attempt]](t.Context(), "invocations.attempts", protocol.ListAttemptsRequest{CallID: id})
		if err != nil || len(physical.Data) != 1 || physical.Data[0].Request == nil || physical.Data[0].Index != 1 || physical.Data[0].Actual.Model != model || physical.Data[0].CallID != id {
			t.Fatalf("physical request after caller reuse = %+v, %v", physical, err)
		}
		original, err := endpoint.ReadContent(t.Context(), physical.Data[0].Request.Ref)
		doc, parseErr := framevalue.ParseJSON(original.Data)
		if err != nil || parseErr != nil || doc != captured.JSON() || protocol.ContentDigest(original.Data) != physical.Data[0].Request.SHA256 {
			t.Fatalf("physical request was not fixed at admission: %s, %v", original.Data, err)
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
	if usage.Totals.Tokens.Input != "20" || len(usage.Data) != 2 {
		t.Fatalf("session usage = %+v", usage)
	}
	for index, bucket := range usage.Data {
		if bucket.Provider != providers[index] || bucket.Model != model || bucket.Tokens.Input != "10" || bucket.Coverage.Possible != 1 || bucket.CallCount != 1 {
			t.Fatalf("model bucket lost its identity or contribution: %+v", bucket)
		}
	}
	query.SessionID = ""
	summary := report(query)
	if !reflect.DeepEqual(usage.Data, summary.Data) || !reflect.DeepEqual(usage.Totals, summary.Totals) {
		t.Fatalf("session and summary account for different calls: %+v / %+v", usage, summary)
	}
	if summary.Totals.Coverage != (protocol.UsageCoverage{Possible: 2, Reported: 2, Estimated: 1, Settled: 2, Unpriced: 1}) ||
		!reflect.DeepEqual(summary.Totals.Estimated, []protocol.Money{{Currency: "USD", Amount: "0"}}) || len(summary.Totals.Cost) != 0 || summary.Totals.Tokens.Cost != nil {
		t.Fatalf("partial pricing lost the estimated zero or claimed a bill: %+v", summary.Totals)
	}
	if summary.Sessions != 1 || summary.Runs != 0 || summary.Totals.CallCount != 2 {
		t.Fatalf("physical groups = %+v", summary)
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
	query.GroupBy = []protocol.UsageDimension{protocol.UsageDay, protocol.UsageOrigin, protocol.UsageSession}
	query.From = &now
	day := report(query)
	if len(day.Data) != 1 || day.Data[0].Day != "2026-10-10" || day.Data[0].SessionID != sessionID || day.Data[0].Origin != string(extension.Human) || day.Data[0].Coverage != summary.Totals.Coverage {
		t.Fatalf("grouped ledger: %+v", day)
	}
	query.From, query.Until = nil, &now
	if excluded := report(query); excluded.Totals.Coverage.Possible != 0 || len(excluded.Data) != 0 || excluded.Totals.Tokens.Input != "" {
		t.Fatalf("exclusive upper bound: %+v", excluded)
	}
}
