package runs

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/scope/core/content"
)

func TestCitedItemExpiresSlowSubscriptionAndReplayCursor(t *testing.T) {
	sessionID, err := identity.NewSession("notes")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := identity.NewRun("notes")
	if err != nil {
		t.Fatal(err)
	}
	segmentID, err := identity.NewSegment("notes")
	if err != nil {
		t.Fatal(err)
	}
	scope := streamScope{Epoch: newReplayEpoch(), RunID: runID, SegmentID: segmentID}
	journal, err := newJournal(scope, Retention{MaxEvents: 8, MaxBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	publish := func(id string, citations ...content.Citation) {
		t.Helper()
		itemID, err := identity.ParseItem(id)
		if err != nil {
			t.Fatal(err)
		}
		item, err := transcript.NewAgentMessage(transcript.ItemIdentity{
			SessionID: sessionID, RunID: scope.RunID,
			ItemID: itemID, OccurredAt: time.Unix(1, 0).UTC(),
		}, transcript.MessageFinalAnswer, []transcript.ContentBlock{{Kind: transcript.TextContent, Text: "Clear.", Citations: citations}})
		if err != nil {
			t.Fatal(err)
		}
		if err := journal.append(Event{RunID: scope.RunID, SegmentID: scope.SegmentID, Payload: ItemCompleted{Item: item}}); err != nil {
			t.Fatal(err)
		}
	}
	publish("item_first")
	slow := journal.tail(t.Context())
	defer slow.Cancel()
	publish("item_quoted", content.Citation{
		Source: content.CitationSource{Kind: content.CitationSourceReference, Value: "field-note"},
		Quote:  strings.Repeat("The sample remained clear. ", 48),
	})
	if err := journal.close(); err != nil {
		t.Fatal(err)
	}
	if _, err := journal.attach(t.Context(), slow.HeadCursor); !errors.Is(err, ErrReplayUnavailable) {
		t.Fatalf("replay from the expired cursor returned %v", err)
	}
	for _, err := range slow.Events {
		if !errors.Is(err, ErrReplayUnavailable) {
			t.Fatalf("slow subscription returned %v", err)
		}
		return
	}
	t.Fatal("slow subscription closed without reporting the expired window")
}
