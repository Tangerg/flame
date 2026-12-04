package bootstrap

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/runtime/internal/testsupport"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
)

func TestProtocolSessionUsageKeepsCompleteProviderModelIdentities(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, stores := openProtocolRuntimeWithStores(t, newReplyStub("unused"))
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	endpoint := host.Endpoint()
	options := protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}}
	created := endpoint.Invoke(t.Context(), delivery.SessionsCreate, protocol.CreateSessionRequest{}, options)
	if created.Failure != nil {
		t.Fatal(created.Failure)
	}
	sessionID := created.Value.(*protocol.Session).ID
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
		response := &chat.Response{Output: &chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, Metadata: &chat.ResponseMetadata{Model: model, Usage: &chat.Usage{InputTokens: 10}}}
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
		physical, err := api.ListModelEndpoints(t.Context(), protocol.ListModelEndpointsRequest{ParentCallID: id})
		if err != nil || len(physical.Data) != 1 || physical.Data[0].Request != captured.JSON().String() {
			t.Fatalf("physical request after caller reuse = %+v, %v", physical, err)
		}
	}
	read := endpoint.Invoke(t.Context(), delivery.UsageSession, protocol.SessionUsageRequest{SessionID: sessionID}, options)
	if read.Failure != nil {
		t.Fatal(read.Failure)
	}
	usage := read.Value.(*protocol.SessionUsage)
	if usage.Total.InputTokens != 20 || len(usage.ByModel) != 2 {
		t.Fatalf("Session usage = %+v", usage)
	}
	for index, bucket := range usage.ByModel {
		if bucket.Key != providers[index]+"/"+model || bucket.Total.InputTokens != 10 || bucket.Coverage.Calls != 1 {
			t.Fatalf("model bucket lost its identity or contribution: %+v", bucket)
		}
	}
	summaryRead := endpoint.Invoke(t.Context(), delivery.UsageSummary, protocol.UsageSummaryRequest{}, options)
	if summaryRead.Failure != nil {
		t.Fatal(summaryRead.Failure)
	}
	summary := summaryRead.Value.(*protocol.UsageSummary)
	if !reflect.DeepEqual(usage.ByModel, summary.ByModel) || !reflect.DeepEqual(usage.RecordedUsage, summary.RecordedUsage) {
		t.Fatalf("Session and summary account for different calls: %+v / %+v", usage, summary)
	}
	if summary.Coverage != (protocol.UsageCoverage{Calls: 2, ReportedCalls: 2, PricedCalls: 1, CompletedCalls: 2}) ||
		summary.RecordedCostUSD == nil || *summary.RecordedCostUSD != 0 || summary.Total.CostUSD != nil {
		t.Fatalf("partial pricing lost the explicitly recorded zero: %+v", summary.RecordedUsage)
	}
	if summary.Sessions != 1 || summary.Runs != 0 || len(summary.ByProvider) != len(providers) {
		t.Fatalf("unexpected physical call groups: %+v", summary)
	}
	for index, bucket := range summary.ByProvider {
		if bucket.Key != providers[index] || !reflect.DeepEqual(bucket.RecordedUsage, usage.ByModel[index].RecordedUsage) {
			t.Fatalf("provider bucket lost its calls: %+v", bucket)
		}
	}
	for _, group := range []struct {
		key     string
		buckets []protocol.UsageBucket
	}{{now.Format(time.DateOnly), summary.ByDay}, {string(extension.Human), summary.ByOrigin}, {"session", summary.ByScope}} {
		if len(group.buckets) != 1 || group.buckets[0].Key != group.key || !reflect.DeepEqual(group.buckets[0].RecordedUsage, summary.RecordedUsage) {
			t.Fatalf("calls grouped under %q = %+v", group.key, group.buckets)
		}
	}
}
