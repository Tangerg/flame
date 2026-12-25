package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func installCallContributor(t *testing.T, r *poMCPRuntime, binary, mode, trace string, contract *plugincontract.Capability) *installedFixture {
	t.Helper()
	files := testPackage(t, "example.call-contributor", map[string]any{
		"managedBackends": []any{map[string]any{"id": "contributor", "runtime": "native", "entry": "contributor", "args": []string{mode, trace}}},
		"contributions":   []any{map[string]any{"id": "contributor", "server": "contributor", "contract": "io.github.tangerg.flame/contracts/contributor.json"}},
	})
	files["io.github.tangerg.flame/contracts/contributor.json"] = contract.Identity().String()
	source := poMCPPackage(t, files)
	content, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "contributor"), content, 0700); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	installed := r.installAndInspect(source, fixtureCommandKey("install-"+mode))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-"+mode))
	installed = r.pluginInstallation(installed.ID)
	if len(installed.Details.Diagnostics) != 0 || len(installed.Details.Servers) != 1 || len(installed.Details.Contributions) != 1 {
		t.Fatalf("public contributor package was not admitted: %+v", installed.Selected)
	}
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	return installed
}

func requireDisconnectedBackend(t *testing.T, r *poMCPRuntime, installation string) {
	t.Helper()
	page := r.must(delivery.MCPServersList, protocol.ListMCPServersRequest{}, "").(*protocol.Page[protocol.MCPServer])
	for _, server := range page.Data {
		if server.Release != nil && server.Release.InstallationID == installation {
			if server.State != protocol.MCPServerDisconnected {
				t.Fatalf("backend activated before its first call: %+v", server)
			}
			return
		}
	}
	t.Fatalf("backend for %s is missing from the server catalog", installation)
}

func waitCallContributorState(t *testing.T, r *poMCPRuntime, installation string, state protocol.MCPServerState) {
	t.Helper()
	r.waitServer(t.Context(), protocol.ListMCPServersRequest{Origin: protocol.MCPOriginInstallation}, installation+" to reach "+string(state), func(server protocol.MCPServer) bool {
		return server.Release != nil && server.Release.InstallationID == installation && server.State == state
	})
}

// contributorChange is what happens to the captured proposal contributor while
// its approval waits across a restart.
type contributorChange int

const (
	keptContributor contributorChange = iota
	withdrawnContributor
	failedContributor
	mismatchedContributor
)

type proposalCase struct {
	name string
	// contributor is the call contributor fixture's mode.
	contributor string
	// approvable proposals are admitted and reach approval; others never do.
	approvable bool
	change     contributorChange
}

var proposalCases = []proposalCase{
	{name: "proposal", contributor: "proposal", approvable: true},
	{name: "invalid-proposal", contributor: "invalid-proposal"},
	{name: "withdrawn-proposal", contributor: "proposal", approvable: true, change: withdrawnContributor},
	{name: "failed-proposal", contributor: "gated-proposal", approvable: true, change: failedContributor},
	{name: "mismatched-proposal", contributor: "gated-proposal", approvable: true, change: mismatchedContributor},
}

// executes reports whether the approved proposal runs against the owner.
func (c proposalCase) executes() bool {
	return c.approvable && c.change != withdrawnContributor
}

func TestInstalledToolProposalIsApprovedExecutedAndRetainedWithoutTransformReplay(t *testing.T) {
	binary := fixturePath("call-contributor")
	reviewsSource := reviewExamplePackage(t)
	for _, test := range proposalCases {
		t.Run(test.name, func(t *testing.T) {
			source := &proposalTraceSource{}
			source.startupStatus.Store(http.StatusOK)
			trace := httptest.NewServer(source)
			defer trace.Close()
			cfg := testRuntimeConfig(t)
			model := delegateRestartModel{chat.ModelFunc(reviewProposalScript)}
			client, err := chatclient.New(model)
			if err != nil {
				t.Fatal(err)
			}
			cfg.modelProviders = testChatResolver(client)
			r := poMCPOpen(t, cfg)
			defer func() { r.close() }()
			reviews := poMCPActivate(r, reviewsSource)
			server := new(installedServerKey(reviews.ID, "reviews"))
			r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
			contract, err := pluginsdk.ToolProposalContract()
			if err != nil {
				t.Fatal(err)
			}
			contributor := installCallContributor(t, r, binary, test.contributor, trace.URL, contract)
			r.must(delivery.BindingsCompose, r.compose(contract.Config().Reference, contributor.source("contributor")), fixtureCommandKey("select-proposals"))
			session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "public proposal"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
			runID := r.runText(session.ID, "update review", fixtureCommandKey("start"))
			pending := r.must(delivery.RequestsList, protocol.ListRequestsRequest{RootRunID: runID}, "").(*protocol.Page[protocol.Request])
			var approvedArguments map[string]any
			if test.approvable {
				encoded, err := json.Marshal(pending)
				if err != nil || len(pending.Data) != 1 {
					t.Fatalf("approval does not contain the final installed proposal: %s, %v", encoded, err)
				}
				proposal := pending.Data[0].Options.Proposal
				if proposal == nil || proposal.Tool.Name != "update_review" || json.Unmarshal(proposal.Arguments, &approvedArguments) != nil || approvedArguments["status"] != "resolved" || approvedArguments["id"] != "example-review" {
					t.Fatalf("approval retained original or unrelated arguments: %s", encoded)
				}
				switch test.change {
				case withdrawnContributor:
					r.must(delivery.PluginsSetEnablement, r.enablement(contributor.ID, false), "withdraw-captured-contributor")
				case failedContributor:
					source.startupStatus.Store(http.StatusServiceUnavailable)
				case mismatchedContributor:
					source.startupStatus.Store(http.StatusNoContent)
				case keptContributor:
				}
				r = reopenPluginRuntime(t, r, &cfg)
				r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
				allow := decision(pending.Data[0], protocol.DecisionAllow)
				switch test.change {
				case keptContributor:
					waitCallContributorState(t, r, contributor.ID, protocol.MCPServerReady)
					r.respond(allow, fixtureCommandKey("approve"))
				case withdrawnContributor:
					lost := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
					if lost.Outcome == nil || lost.Outcome.Kind != runoutcome.Lost {
						t.Fatalf("withdrawn captured contributor blocked or silently changed waiting recovery: %+v", lost)
					}
				case failedContributor, mismatchedContributor:
					waitCallContributorState(t, r, contributor.ID, protocol.MCPServerFailed)
					r.startWorkers()
					r.mustFail(delivery.RunsRespond, allow, fixtureCommandKey("approve-too-early"), protocol.ErrPluginUnavailable)
					source.startupStatus.Store(http.StatusOK)
					r.respond(allow, fixtureCommandKey("approve"))
				}
			} else if len(pending.Data) != 0 {
				t.Fatalf("invalid transformed arguments reached approval: %+v", pending.Data)
			}
			items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(r.t, r.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
			found := false
			for _, item := range items.Data {
				if item.Body.Tool == nil || item.Body.Tool.Name != "update_review" {
					continue
				}
				found = true
				var executed map[string]any
				if test.executes() && (json.Unmarshal(item.Body.Arguments, &executed) != nil || !reflect.DeepEqual(executed, approvedArguments)) {
					t.Fatalf("executed/history arguments differ from approval: approved=%+v executed=%+v", approvedArguments, item.Body.Arguments)
				}
				encoded, err := json.Marshal(item.Body)
				if err != nil || (test.executes() && (item.State != protocol.ItemSettled || !strings.Contains(string(encoded), `resolved`) || !strings.Contains(string(encoded), `updated`))) || (!test.executes() && item.State == protocol.ItemSettled) {
					t.Fatalf("executed/history outcome differs from final admission: %+v, %s, %v", item, encoded, err)
				}
			}
			if !found || source.transformations.Load() != 1 {
				t.Fatalf("proposal missing or replayed across approval/restart: found=%v transformations=%d", found, source.transformations.Load())
			}
			current := readReview(r, reviews)
			expectedRevision, expectedStatus := int64(2), "resolved"
			if !test.executes() {
				expectedRevision, expectedStatus = 1, "open"
			}
			if current.Revision != expectedRevision || current.Status != expectedStatus {
				t.Fatalf("private owner differs from final admission: %+v", current)
			}
		})
	}
}

type proposalTraceSource struct {
	startupStatus   atomic.Int32
	transformations atomic.Int32
}

func (s *proposalTraceSource) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet {
		w.WriteHeader(int(s.startupStatus.Load()))
		return
	}
	s.transformations.Add(1)
	w.WriteHeader(http.StatusNoContent)
}

// reviewProposalScript discovers the review update tool and proposes reopening
// the review; the contributor transforms that proposal before approval.
func reviewProposalScript(_ context.Context, request *chat.Request) (*chat.Response, error) {
	for _, message := range request.Messages {
		for _, part := range message.Parts {
			if part.ToolResult != nil && part.ToolResult.Name == "reviews_update_review" {
				return completedTextResponse("observed"), nil
			}
		}
	}
	if len(request.Tools) == 0 {
		return completedTextResponse("auxiliary"), nil
	}
	call := deferredToolCall(request, "provider-proposal", chat.ToolCall{ID: "provider-proposal", Name: "reviews_update_review", Arguments: `{"id":"example-review","expected_revision":1,"status":"open"}`})
	message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
}
