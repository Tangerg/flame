package runs

import (
	"context"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	corechat "github.com/Tangerg/scope/core/chat"
)

type segmentSpec struct {
	RunID             identity.RunID
	SegmentID         identity.SegmentID
	SessionID         identity.SessionID
	WorkspaceCWD      string
	Isolated          bool
	ExecutorID        string
	Opening           segmentOpening
	CommandAcceptance *CommandIdentity
	admission         ownership.RunAdmission
	staged            *stagedExecutionHandoff
	BeginExecution    func(context.Context) error
	DetachActivation  bool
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
	ConversationInput *corechat.Message
	ModelOnlyInput    bool
	Capabilities      run.Capabilities
	MaxModelCalls     int64
	Generation        run.Generation
}

type treeResumption struct {
	Continuation          *treeContinuation
	Input                 []transcript.ContentBlock
	ResumeAcceptance      *ResumeAcceptance
	StageLiveContinuation func(context.Context) error
	CommitOpening         func(context.Context, OpeningCommit) error
	toolAttempts          []OpenToolInvocation
}

func (o rootOpening) draft(spec segmentSpec) run.Draft {
	return run.Draft{
		RunID:             spec.RunID,
		SessionID:         spec.SessionID,
		SegmentID:         spec.SegmentID,
		ModelSelection:    o.ModelSelection,
		GoalIncarnationID: o.GoalIncarnationID, GoalRevision: o.GoalRevision,
		Capabilities:  o.Capabilities,
		MaxModelCalls: o.MaxModelCalls, Generation: o.Generation,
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

func (s segmentSpec) openingUserText() string {
	root, _ := s.Opening.(rootOpening)
	return root.OpeningUserText
}

func (s segmentSpec) executorRef() ExecutorRef {
	return ExecutorRef{SessionID: s.SessionID, ExecutorID: s.ExecutorID}
}
