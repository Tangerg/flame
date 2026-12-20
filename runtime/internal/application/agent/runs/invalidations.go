package runs

import (
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
)

type runPublications struct {
	previews      previewFeed
	openings      OpeningCommitter
	events        EventCommitter
	barriers      TreeBarrierCommitter
	fileChanges   func(workspace.FileChangeNotice)
	invalidations invalidation.Publish
	now           func() time.Time
}

func newRunPublications(
	projection PublicationPorts,
	invalidations invalidation.Publish,
	now func() time.Time,
) runPublications {
	return runPublications{
		openings:      projection.Openings,
		events:        projection.Events,
		barriers:      projection.Barriers,
		fileChanges:   projection.FileChanges,
		invalidations: invalidations,
		now:           now,
	}
}

func (r *runPublications) nowUTC() time.Time { return r.now().UTC() }

func (r *runPublications) event(runID identity.RunID, segmentID identity.SegmentID, reduced reduction) Event {
	return Event{
		RunID: runID, SegmentID: segmentID,
		Timestamp: r.nowUTC(), Payload: reduced.Event,
	}
}

// A restored Segment needs the same invalidation when its journal becomes
// available without changing the durable Run.
func (r *runPublications) publishRunMoved(sessionID identity.SessionID, runID identity.RunID) {
	r.invalidations.Notify(
		invalidation.InSession(invalidation.Runs, sessionID, runID),
		invalidation.InSession(invalidation.Sessions, sessionID),
	)
}

func (r *runPublications) publishView(sessionID identity.SessionID) {
	r.invalidations.Notify(invalidation.InSession(invalidation.View, sessionID))
}

func (r *runPublications) publishWaitingMoved(sessionID identity.SessionID, runID identity.RunID) {
	r.invalidations.Notify(
		invalidation.InSession(invalidation.Runs, sessionID, runID),
		invalidation.InSession(invalidation.Interrupts, sessionID, runID),
		invalidation.InSession(invalidation.Sessions, sessionID),
	)
}

func (r *runPublications) publishWaitingSubtreeCanceled(
	sessionID identity.SessionID,
	rootRunID identity.RunID,
	affectedRunIDs []identity.RunID,
) {
	r.invalidations.Notify(
		invalidation.InSession(invalidation.Runs, sessionID, affectedRunIDs...),
		invalidation.InSession(invalidation.Interrupts, sessionID, rootRunID),
		invalidation.InSession(invalidation.Sessions, sessionID),
	)
}

func (r *runPublications) publishApprovalsChanged() {
	r.invalidations.Notify(invalidation.Notice{Resource: invalidation.Approvals})
}

func (r *runPublications) publishGoalMoved(sessionID identity.SessionID) {
	r.invalidations.Notify(invalidation.InSession(invalidation.Goals, sessionID))
}
