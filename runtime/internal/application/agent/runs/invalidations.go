package runs

import (
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type runPublications struct {
	previews      previewFeed
	openings      OpeningCommitter
	events        EventCommitter
	barriers      TreeBarrierCommitter
	fileChanges   func(workspace.FileChangeNotice)
	invalidations invalidation.Publish
}

func newRunPublications(
	projection PublicationPorts,
	invalidations invalidation.Publish,
) runPublications {
	return runPublications{
		openings:      projection.Openings,
		events:        projection.Events,
		barriers:      projection.Barriers,
		fileChanges:   projection.FileChanges,
		invalidations: invalidations,
	}
}

// A restored Segment changes the actions available to observers even if
// the durable Run itself has not changed.
func (r *runPublications) publishRunsMoved(sessionID identity.SessionID, runIDs ...identity.RunID) {
	r.invalidations.Notify(
		invalidation.InSession(invalidation.Runs, sessionID, runIDs...),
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

func (r *runPublications) publishInterruptsMoved(sessionID identity.SessionID, runID identity.RunID) {
	r.invalidations.Notify(invalidation.InSession(invalidation.Interrupts, sessionID, runID))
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
