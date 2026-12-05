package bootstrap

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestFeedbackReceiptAndOriginalAnnotationSurviveWithdrawalAndRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "feedback"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerDisconnected)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, "new-session").(*protocol.Session)
	in := protocol.FeedbackRequest{SessionID: session.ID, Payload: `{"criteria":{"traceability":"met"},"text":" exact text "}`}
	contribution := installed.Selected.Contributions[0]
	in.Source = &extension.ContributionSource{InstallationID: installed.ID, Release: installed.Selected.Digest, Contribution: contribution.ID}
	stale := in
	other := *in.Source
	other.Release = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	stale.Source = &other
	if res := r.Endpoint().Invoke(t.Context(), "feedback.create", stale, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: "stale"}); res.Failure == nil {
		t.Fatal("action silently rebound to a different release")
	}
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerDisconnected)
	r.must("feedback.create", in, "vote")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	invalid := in
	invalid.Payload = `{"criteria":{"traceability":"unknown"}}`
	for range 2 {
		result := r.Endpoint().Invoke(t.Context(), "feedback.create", invalid, protocol.CallMetadata{
			RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: "invalid-rubric",
		})
		if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
			t.Fatalf("invalid rubric result = %v", result.Failure)
		}
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	r = reopenPluginRuntime(t, r, &cfg)
	r.must("feedback.create", in, "vote")
	if result := r.Endpoint().Invoke(t.Context(), "feedback.create", in, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: "second-vote"}); result.Failure == nil {
		t.Fatal("withdrawn provider admitted a new annotation")
	}
	exported, err := r.api.ExportTrajectory(t.Context(), protocol.ExportTrajectoryRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	notes := exported.Trajectory.Annotations
	if len(notes) != 1 || notes[0].Source.InstallationID != installed.ID || notes[0].Source.Release != installed.Selected.Digest || notes[0].Source.ContractReference != pluginsdk.FeedbackReference {
		t.Fatalf("lost or duplicated source evidence: %+v", notes)
	}
	want, err := framevalue.ParseJSON([]byte(in.Payload))
	if err != nil {
		t.Fatal(err)
	}
	got, err := framevalue.ParseJSON(notes[0].Content)
	if err != nil || got != want {
		t.Fatalf("changed observation %s, %v", got.String(), err)
	}
}
