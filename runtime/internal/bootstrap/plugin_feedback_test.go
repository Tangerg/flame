package bootstrap

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *poMCPRuntime) feedbackForReply() (protocol.FeedbackRequest, string, *installedFixture) {
	t := r.t
	t.Helper()
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "feedback"))
	r.awaitBackend(installed.ID, protocol.BackendIdle)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("new-session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Review this reply", fixtureCommandKey("feedback-run"))
	items, err := r.api.query[*protocol.ItemPage](t.Context(), "items.list", protocol.ListItemsRequest{SessionKey: session.Key(), RunID: runID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	var target protocol.Item
	for _, item := range items.Data {
		if item.Kind == protocol.ItemAssistant {
			target = item
		}
	}
	roles := r.must("bindings.roles", protocol.ListRolesRequest{Role: pluginsdk.FeedbackReference}, "").(*protocol.Page[protocol.Role])
	if target.EvidenceDigest == "" || len(roles.Data) != 1 || roles.Data[0].Resolved == nil {
		t.Fatalf("missing evidence or feedback selection: %+v, %+v", target, roles)
	}
	in := protocol.FeedbackRequest{SessionKey: session.Key(), Observation: protocol.Observation{Target: protocol.Ref{Type: "Item", ID: target.ID}, Digest: target.EvidenceDigest, Source: *roles.Data[0].Resolved, Payload: []byte(`{"criteria":{"traceability":"met"},"text":" exact text "}`)}}
	return in, runID, installed
}

func TestFeedbackReceiptAndOriginalAnnotationSurviveWithdrawalAndRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	in, runID, installed := r.feedbackForReply()
	stale := in
	stale.Source.Release = strings.Repeat("a", 64)
	if res := r.Endpoint().Invoke(t.Context(), "feedback.record", stale, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("stale")}); res.Failure == nil {
		t.Fatal("action silently rebound to a different release")
	}
	r.awaitBackend(installed.ID, protocol.BackendIdle)
	read := protocol.ListTrajectoryRequest{SessionKey: in.SessionKey, RunID: runID, PageQuery: protocol.PageQuery{Limit: new(1)}}
	first, err := r.api.query[*protocol.Page[protocol.Trace]](t.Context(), "trajectory.list", read)
	if err != nil || first.NextCursor == "" || first.Data[0].ItemID == in.Target.ID {
		t.Fatalf("first trace page: %+v, %v", first, err)
	}
	note := r.must("feedback.record", in, fixtureCommandKey("vote")).(*protocol.Annotation)
	read.Cursor = first.NextCursor
	seen := false
	for read.Cursor != "" {
		page, err := r.api.query[*protocol.Page[protocol.Trace]](t.Context(), "trajectory.list", read)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range page.Data {
			if entry.ItemID == in.Target.ID {
				seen = true
				if len(entry.Annotations) != 0 {
					t.Fatal("a later annotation leaked into the earlier read point")
				}
			}
		}
		read.Cursor = page.NextCursor
	}
	if !seen {
		t.Fatal("target vanished while paging")
	}
	correction := in
	correction.SupersedesID = note.ID
	correction.Payload = []byte(`{"rating":"positive"}`)
	correction.Block = new(0)
	correction.Span = &protocol.Span{StartLine: 1, StartColumn: 1, EndLine: 1, EndColumn: 2}
	second := r.must("feedback.record", correction, fixtureCommandKey("correct")).(*protocol.Annotation)
	r.mustFail("feedback.record", correction, fixtureCommandKey("repeat-correction"), protocol.ErrSourceChanged)
	r.awaitBackend(installed.ID, protocol.BackendRunning)
	invalid := in
	invalid.Payload = []byte(`{"criteria":{"traceability":"unknown"}}`)
	for range 2 {
		result := r.Endpoint().Invoke(t.Context(), "feedback.record", invalid, protocol.CommandOptions{
			IdempotencyKey: fixtureCommandKey("invalid-rubric"),
		})
		if !errors.Is(result.Failure, protocol.ErrPluginRefused) {
			t.Fatalf("invalid rubric result = %v", result.Failure)
		}
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.must("feedback.record", in, fixtureCommandKey("vote"))
	if result := r.Endpoint().Invoke(t.Context(), "feedback.record", in, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("second-vote")}); result.Failure == nil {
		t.Fatal("withdrawn provider admitted a new annotation")
	}
	page, err := r.api.query[*protocol.Page[protocol.Trace]](t.Context(), "trajectory.list", protocol.ListTrajectoryRequest{SessionKey: in.SessionKey, ItemID: in.Target.ID, Kind: "item"})
	if err != nil || len(page.Data) != 1 {
		t.Fatalf("read annotated trace: %+v, %v", page, err)
	}
	notes := page.Data[0].Annotations
	if len(notes) != 2 || notes[0].ID != note.ID || notes[1].ID != second.ID || notes[1].SupersedesID != notes[0].ID || notes[0].Source.InstallationID != installed.ID || notes[0].Source.Release != installed.Selected.Digest || notes[0].Source.Contract != pluginsdk.FeedbackReference || notes[0].Source.ContractDigest == "" || page.Data[0].EvidenceDigest != in.Digest {
		t.Fatalf("lost or duplicated source evidence: %+v", notes)
	}
	want, err := framevalue.ParseJSON([]byte(in.Payload))
	if err != nil {
		t.Fatal(err)
	}
	got, err := framevalue.ParseJSON(notes[0].Payload)
	if err != nil || got != want {
		t.Fatalf("changed observation %s, %v", got.String(), err)
	}
}

func TestFeedbackUsesTheWholeFileOnEachSideOfTheChange(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const path = "data.txt"
	before := strings.Repeat("a", 70000) + "\n"
	after := before + "next line\nlast line"
	name := filepath.Join(source, path)
	if err := os.WriteFile(name, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", path)
	git("commit", "--quiet", "-m", "one long line")
	if err := os.WriteFile(name, []byte(after), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	in, _, _ := r.feedbackForReply()
	list := r.changes(source, protocol.CompareAll)
	if len(list.Data) != 1 || list.Data[0].Path != path ||
		list.Data[0].BeforeDigest != fmt.Sprintf("%x", sha256.Sum256([]byte(before))) ||
		list.Data[0].AfterDigest != fmt.Sprintf("%x", sha256.Sum256([]byte(after))) {
		t.Fatalf("file identities = %+v", list.Data)
	}
	for _, test := range []struct {
		side protocol.ReviewSide
		last int
	}{{protocol.SideBefore, 1}, {protocol.SideAfter, 3}} {
		in.Location = &protocol.ReviewLocation{Comparison: list.Comparison, ChangeID: list.Data[0].ID, Path: path, Side: test.side, FirstLine: test.last, LastLine: test.last}
		note := r.must("feedback.record", in, fixtureCommandKey(string(test.side))).(*protocol.Annotation)
		if note.Location == nil || *note.Location != *in.Location {
			t.Fatalf("recorded location = %+v, want %+v", note.Location, in.Location)
		}
		in.Location.LastLine++
		r.mustFail("feedback.record", in, fixtureCommandKey(string(test.side)+"-past-end"), protocol.ErrLocationInvalid)
	}
}
