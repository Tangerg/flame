package sessions

import (
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (c *Coordinator) publishSessionMoved(sessionID identity.SessionID) {
	c.invalidations.Notify(invalidation.InSession(invalidation.Sessions, sessionID))
}

func (c *Coordinator) publishRunsMoved(sessionID identity.SessionID, copied []run.Run) {
	runIDs := make([]identity.RunID, len(copied))
	for index, value := range copied {
		runIDs[index] = value.ID()
	}
	c.invalidations.Notify(invalidation.Notice{
		Resource: invalidation.Runs, SessionIDs: []identity.SessionID{sessionID}, RunIDs: runIDs,
	})
}

func (c *Coordinator) publishPlanMoved(sessionIDs ...identity.SessionID) {
	c.invalidations.Notify(invalidation.InSessions(invalidation.Plan, sessionIDs...))
}

func (c *Coordinator) publishAggregateMoved(id identity.SessionID, previous invalidation.SessionScope, runIDs []identity.RunID) {
	for _, resource := range []invalidation.Resource{
		invalidation.Sessions, invalidation.Runs, invalidation.Interrupts, invalidation.Goals,
		invalidation.Plan, invalidation.Settings, invalidation.Usage, invalidation.Feedback,
	} {
		notice := invalidation.InSession(resource, id)
		notice.Previous = previous
		if resource == invalidation.Runs {
			notice.RunIDs = runIDs
		}
		c.invalidations.Notify(notice)
	}
}
