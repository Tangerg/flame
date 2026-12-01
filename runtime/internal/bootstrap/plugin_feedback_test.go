package bootstrap

import (
	json "encoding/json/v2"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
)

func TestFeedbackReceiptAndOriginalAnnotationSurviveWithdrawalAndRestart(t *testing.T) {
	cfg := poMCPConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "feedback"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerDisconnected)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, "new-session").(*protocol.Session)
	in := protocol.FeedbackRequest{SessionID: session.ID, Rating: protocol.FeedbackPositive, Text: " exact text "}
	contribution := installed.Selected.Contributions[0]
	in.Source = &extension.ContributionSource{InstallationID: installed.ID, Release: installed.Selected.Digest, Contribution: contribution.ID}
	stale := in
	other := *in.Source
	other.Release = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	stale.Source = &other
	if res := r.endpoint.Invoke(t.Context(), "feedback.create", stale, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: "stale"}); res.Failure == nil {
		t.Fatal("action silently rebound to a different release")
	}
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerDisconnected)
	r.must("feedback.create", in, "vote")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	r = reopenPluginRuntime(t, r, &cfg)
	r.must("feedback.create", in, "vote")
	if result := r.endpoint.Invoke(t.Context(), "feedback.create", in, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: "second-vote"}); result.Failure == nil {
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
	var signal pluginsdk.FeedbackSignal
	if err := json.Unmarshal(notes[0].Content, &signal); err != nil || signal.Text != in.Text || signal.Rating != in.Rating {
		t.Fatalf("changed observation %+v %v", signal, err)
	}
}
