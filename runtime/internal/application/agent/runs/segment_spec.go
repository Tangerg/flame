package runs

import (
	"context"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
)

// The pump owns the admitted tree until its boundary. The messages,
// checkpoints and callbacks needed to open it end with activation.
type segmentScope struct {
	RunID      identity.RunID
	SegmentID  identity.SegmentID
	SessionID  identity.SessionID
	Workspace  session.Workspace
	Isolated   bool
	ExecutorID string
	admission  ownership.RunAdmission
}

type segmentSpec struct {
	segmentScope
	Opening           segmentOpening
	CommandAcceptance *CommandIdentity
	staged            *stagedExecutionHandoff
	BeginExecution    func(context.Context) error
	// Work replaces the executor of a Run that only Runtime itself carries out.
	// Its context ends with a stop.
	Work             func(context.Context) iter.Seq[ExecutorEvent]
	DetachActivation bool
}

type segmentOpening interface{ segmentOpening() }

type rootOpening struct {
	ModelSelection    flamemodel.Selection
	GoalIncarnationID goalref.IncarnationID
	GoalRevision      uint64
	InitialSession    *session.Session
	Basis             *OpeningBasis
	Actor             *operation.Actor
	CreatedAt         time.Time
	OpeningUserText   string
	Input             []transcript.ContentBlock
	ConversationInput *chat.Message
	ModelOnlyInput    bool
	Capabilities      run.Capabilities
	MaxModelCalls     int64
	Generation        run.Generation
	Compaction        *run.CompactionRequest
}

type treeResumption struct {
	Continuation          *treeContinuation
	Input                 *ResumeInput
	ResumeAcceptance      *ResumeAcceptance
	StageLiveContinuation func(context.Context) error
	CommitResume          func(context.Context, run.TreeResumeDraft) error
}

func (o rootOpening) draft(spec segmentSpec) run.Draft {
	return run.Draft{
		RunID:             spec.RunID,
		SessionID:         spec.SessionID,
		SegmentID:         spec.SegmentID,
		ModelSelection:    o.ModelSelection,
		GoalIncarnationID: o.GoalIncarnationID, GoalRevision: o.GoalRevision,
		Capabilities:  o.Capabilities,
		MaxModelCalls: o.MaxModelCalls, Generation: o.Generation, Compaction: o.Compaction,
		CreatedAt: o.CreatedAt,
	}
}

func (rootOpening) segmentOpening()    {}
func (treeResumption) segmentOpening() {}

func (r treeResumption) restoresSegments(rootRunID identity.RunID) bool {
	root, found := r.Continuation.run(rootRunID)
	return found && root.State() == run.Running
}

func (s segmentSpec) restoresSegments() bool {
	resumption, ok := s.Opening.(treeResumption)
	return ok && resumption.restoresSegments(s.RunID)
}

func (s segmentSpec) liveContinuationStage() (func(context.Context) error, bool) {
	resumption, ok := s.Opening.(treeResumption)
	if !ok || resumption.StageLiveContinuation == nil {
		return nil, false
	}
	return resumption.StageLiveContinuation, true
}

func (s segmentScope) executorRef() ExecutorRef {
	return ExecutorRef{SessionID: s.SessionID, ExecutorID: s.ExecutorID}
}
