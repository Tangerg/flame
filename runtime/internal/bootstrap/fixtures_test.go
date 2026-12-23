package bootstrap

import (
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	runsapp "github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

type sessionStores struct {
	*persistence.SessionStores
	bundle  *persistence.Bundle
	history *runsapp.ConversationHistory
}

func bootstrapPending(
	runID, memberID, itemID string,
	barrierCreatedAt time.Time,
) runsapp.Pending {
	return runsapp.Pending{
		ExecutorID: "turn_" + runID,
		Interrupts: []runsapp.OpenInterrupt{{
			ItemID: testsupport.MustItemID(itemID), MemberID: memberID, RequestID: "request-" + memberID,
		}},
		Continuations: []runsapp.Continuation{{
			RunID:    testsupport.MustRunID(runID),
			MemberID: memberID,
		}},
		CreatedAt: barrierCreatedAt,
	}
}

func bootstrapCheckpoint(rootMemberID, sessionID string) runsapp.ExecutorCheckpoint {
	return runsapp.ExecutorCheckpoint{
		RootMemberID: rootMemberID,
		Payload:      []byte("opaque executor checkpoint"),
		BuildID:      bootstrapCheckpointBuildID,
		SessionID:    testsupport.MustSessionID(sessionID),
	}
}

const bootstrapCheckpointBuildID = testsupport.BuildID

func mustPlanCoordinator(deps sessions.PlanDependencies) *sessions.PlanCoordinator {
	if deps.Workflow == nil {
		deps.Workflow = testsupport.PlanWorkflow{}
	}
	if deps.Invalidations == nil {
		deps.Invalidations = func(invalidation.Notice) {}
	}
	coordinator, err := sessions.NewPlanCoordinator(deps)
	if err != nil {
		panic(err)
	}
	return coordinator
}

func newWriteSetStores(t *testing.T, db *persistence.Bundle) sessionStores {
	t.Helper()
	history, err := runsapp.NewConversationHistory(db.Conversations)
	if err != nil {
		t.Fatal(err)
	}
	stores, err := db.SessionStores(history)
	if err != nil {
		t.Fatal(err)
	}
	return sessionStores{SessionStores: stores, bundle: db, history: history}
}
