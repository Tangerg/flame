package runs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	"go.opentelemetry.io/otel"
)

type Openings struct {
	commandAcceptances commandAcceptanceReader
	startAdmissions    *keylock.Set
	rootStarts         RootExecutionStarter
	conversation       ConversationReader
	workingContexts    WorkingContextComposer
	models             modelAdmitter
	modelSelector      models.Selector
	sessionReader      sessionReader
	sessionCreator     sessionCreator
	rootRuns           rootRunReader
	isolation          isolationProvider
	compactor          ContextCompactor
	releases           ExecutionReleaser
	admission          *ownership.Gate
	segments           *Segments
}

type OpeningDependencies struct {
	CommandAcceptances commandAcceptanceReader
	RootStarts         RootExecutionStarter
	Releases           ExecutionReleaser
	Conversation       ConversationReader
	WorkingContexts    WorkingContextComposer
	Models             modelAdmitter
	ModelSelector      models.Selector
	Sessions           sessionReader
	SessionCreator     sessionCreator
	RootRuns           rootRunReader
	Segments           *Segments
	Admissions         *ownership.Gate
	Isolation          isolationProvider
	Compactor          ContextCompactor
}

func NewOpenings(deps OpeningDependencies) (*Openings, error) {
	if err := dependency.Require("runs", dependency.Set{
		"command acceptance reader": deps.CommandAcceptances,
		"root execution starter":    deps.RootStarts,
		"execution releaser":        deps.Releases,
		"conversation reader":       deps.Conversation,
		"working context composer":  deps.WorkingContexts,
		"model admitter":            deps.Models,
		"session reader":            deps.Sessions,
		"session creator":           deps.SessionCreator,
		"root run reader":           deps.RootRuns,
		"segment supervisor":        deps.Segments,
		"admission gate":            deps.Admissions,
		"isolation provider":        deps.Isolation,
		"context compactor":         deps.Compactor,
		"model selector":            deps.ModelSelector,
	}); err != nil {
		return nil, err
	}
	return &Openings{
		commandAcceptances: deps.CommandAcceptances,
		startAdmissions:    keylock.NewSet(),
		rootStarts:         deps.RootStarts,
		conversation:       deps.Conversation,
		workingContexts:    deps.WorkingContexts,
		models:             deps.Models,
		modelSelector:      deps.ModelSelector,
		sessionReader:      deps.Sessions,
		sessionCreator:     deps.SessionCreator,
		rootRuns:           deps.RootRuns,
		isolation:          deps.Isolation,
		compactor:          deps.Compactor,
		releases:           deps.Releases,
		admission:          deps.Admissions,
		segments:           deps.Segments,
	}, nil
}

func (o *Openings) AdmitSelection(ctx context.Context, selection flamemodel.Selection, origin modelref.ChatOrigin) error {
	if err := o.models.AdmitSelection(ctx, selection, origin); err != nil {
		return fmt.Errorf("runs: admit model selection: %w", err)
	}
	return nil
}

func (o *Openings) WaitSessionStartable(ctx context.Context, sessionID identity.SessionID) error {
	for {
		if err := frame.ContextError(ctx); err != nil {
			return err
		}
		// A Session edit can change which tree blocks the Run. Its release
		// must invalidate both the Session read and the readiness observation.
		changed := o.admission.Changes()
		sess, err := o.sessionReader.Get(ctx, sessionID)
		if err != nil {
			return err
		}
		ready, err := o.admission.RunStartable(sess.ID(), sess.Workspace().Path())
		if err != nil {
			return err
		}
		if ready {
			active, err := o.rootRuns.ActiveRoot(ctx, sess.ID())
			if err := errors.Join(err, frame.ContextError(ctx)); err != nil {
				return err
			}
			if active == nil {
				select {
				case <-changed:
					continue
				default:
					return nil
				}
			}
		}
		if err := waitForAdmissionChange(ctx, changed); err != nil {
			return err
		}
	}
}

func waitForAdmissionChange(ctx context.Context, changed <-chan struct{}) error {
	ctx, span := otel.Tracer("github.com/Tangerg/flame/runtime/internal/application/agent/runs").Start(ctx, "wait for session admission")
	defer span.End()
	return completion.Wait(ctx, changed)
}

type rootStartPreparation struct {
	command         StartCommand
	session         session.Session
	draft           RootExecutionStart
	message         chat.Message
	openingUserText string
}

func (o *Openings) Start(ctx context.Context, cmd StartCommand) (StartResult, error) {
	if cmd.NewSession != nil {
		if !cmd.SessionID.IsZero() || cmd.Acceptance == nil {
			return StartResult{}, fmt.Errorf("%w: new session opening requires its own target and command identity", ErrInvalidStart)
		}
	} else if err := cmd.SessionID.Validate(); err != nil {
		return StartResult{}, fmt.Errorf("%w: %w", ErrInvalidStart, err)
	}
	if cmd.Acceptance != nil {
		if err := cmd.Acceptance.Validate(); err != nil {
			return StartResult{}, fmt.Errorf("%w: %w", ErrInvalidStart, err)
		}
		release, err := o.startAdmissions.Acquire(ctx, cmd.Acceptance.Key)
		if err != nil {
			return StartResult{}, err
		}
		defer release()
		reopened, found, err := lookupAcceptedCommand(ctx, o.commandAcceptances, *cmd.Acceptance, startOperation(cmd.Acceptance.Key, cmd.GoalIncarnationID))
		if err != nil {
			return StartResult{}, err
		}
		if found {
			return reopened, nil
		}
	}
	return o.startRoot(ctx, cmd.clone())
}

func (o *Openings) startRoot(ctx context.Context, cmd StartCommand) (result StartResult, err error) {
	segmentID := newSegmentID()
	modelOnlyInput := !cmd.GoalIncarnationID.IsZero()
	runAdmission, preparation, err := o.admitRootStart(ctx, cmd)
	if err != nil {
		return StartResult{}, err
	}
	defer runAdmission.Discard()

	cmd = preparation.command
	sess := preparation.session
	draft := preparation.draft
	hasRootRun, err := o.rootRuns.HasRootRun(ctx, sess.ID())
	if err != nil {
		return StartResult{}, err
	}
	draft.RunID = NewRunID()
	history, err := o.conversation.View(ctx, sess.ID())
	if err != nil {
		return StartResult{}, fmt.Errorf("runs: read conversation for session %q: %w", sess.ID(), err)
	}
	if err := o.sessionReader.RequireWorkspace(sess.Workspace()); err != nil {
		return StartResult{}, err
	}
	draft.ExecutionScope = ExecutionScope{
		SessionID: sess.ID(), Workspace: sess.Workspace(),
		Project: sess.Project(), GoalIncarnationID: cmd.GoalIncarnationID,
	}
	if sess.Isolated() {
		draft.IsolatedCopy, err = o.isolation.Isolate(ctx, sess.ID(), sess.Workspace())
		if err != nil {
			return StartResult{}, fmt.Errorf("%w: %w", ErrIsolationUnavailable, err)
		}
	}
	composed, err := o.workingContexts.ComposeWorkingContext(ctx, WorkingContextInput{
		ExecutionScope: draft.ExecutionScope,
		Message:        preparation.message,
		FirstRun:       !hasRootRun,
	})
	if err != nil {
		return StartResult{}, fmt.Errorf("runs: compose working context: %w", err)
	}
	draft.Instructions, draft.Conversation = composed.Instructions, append(history.Messages(), composed.Message)
	request := &chat.Request{Messages: append([]chat.Message{draft.SystemMessage()}, draft.Conversation...)}
	if draft.Options != nil {
		request.Options = draft.Options.Clone()
	}
	selected, err := o.modelSelector.SelectModel(ctx, models.SelectionInput{Use: flamemodel.Interaction, Proposed: draft.ModelSelection, Request: request.Clone()})
	if err != nil {
		return StartResult{}, fmt.Errorf("runs: select opening model: %w", err)
	}
	if err := selected.ValidateExact(); err != nil {
		return StartResult{}, err
	}
	if selected != draft.ModelSelection {
		if err := o.AdmitSelection(ctx, selected, draft.ChatOrigin); err != nil {
			return StartResult{}, err
		}
		draft.ModelSelection = selected
	}
	ref, err := o.rootStarts.StageRoot(ctx, draft)
	if err != nil {
		return StartResult{}, err
	}
	staged := ownStagedExecution(o.releases, ref)
	defer func() {
		err = staged.abandon(ctx, err, "staged root execution")
		if err != nil {
			result = StartResult{}
		}
	}()

	runID := draft.RunID
	createdAt := time.Now().UTC()
	var initial *session.Session
	if cmd.NewSession != nil {
		initial = &sess
	}
	owner, err := o.segments.openSegment(ctx, segmentSpec{
		RunID:      runID,
		SegmentID:  segmentID,
		SessionID:  sess.ID(),
		Workspace:  sess.Workspace(),
		Isolated:   sess.Isolated(),
		ExecutorID: ref.ExecutorID,
		Opening: rootOpening{
			ModelSelection:    draft.ModelSelection,
			GoalIncarnationID: cmd.GoalIncarnationID, GoalRevision: cmd.GoalRevision,
			InitialSession:    initial,
			Basis:             cmd.Basis,
			Actor:             cmd.Actor,
			CreatedAt:         createdAt,
			OpeningUserText:   preparation.openingUserText,
			Input:             cmd.Input,
			ConversationInput: new(composed.Message.Clone()),
			ModelOnlyInput:    modelOnlyInput,
			Capabilities:      cmd.Capabilities,
			MaxModelCalls:     cmd.MaxModelCalls, Generation: run.GenerationFrom(draft.Options),
		},
		CommandAcceptance: cmd.Acceptance,
		admission:         runAdmission,
		staged:            staged,
		DetachActivation:  true,
		BeginExecution: func(beginCtx context.Context) error {
			return o.rootStarts.BeginRoot(beginCtx, ref)
		},
	})
	if err != nil {
		return StartResult{}, o.resolveOpeningError(ctx, sess.ID(), err)
	}
	o.segments.publications.publishRunMoved(sess.ID(), runID)
	return StartResult{
		RunID: runID,
		Wait:  owner.waitRoot,
	}, nil
}

// An edit committed between the read and the claim would stage the Segment under a
// policy no admission covers, so preparation is re-derived until the admitted
// Session is the prepared one.
func (o *Openings) admitRootStart(
	ctx context.Context,
	cmd StartCommand,
) (ownership.RunAdmission, rootStartPreparation, error) {
	for {
		preparation, err := o.prepareRootStart(ctx, cmd)
		if err != nil {
			return ownership.RunAdmission{}, rootStartPreparation{}, err
		}
		runAdmission, err := o.claimFreshRun(ctx, preparation.session.ID(), preparation.session.Workspace().Path())
		if err != nil {
			return ownership.RunAdmission{}, rootStartPreparation{}, err
		}
		if cmd.NewSession != nil {
			return runAdmission, preparation, nil
		}
		committed, err := o.sessionReader.Get(ctx, preparation.session.ID())
		if err != nil {
			runAdmission.Discard()
			return ownership.RunAdmission{}, rootStartPreparation{}, err
		}
		if committed.Revision() == preparation.session.Revision() && committed.Defaults().Version == preparation.session.Defaults().Version {
			return runAdmission, preparation, nil
		}
		runAdmission.Discard()
	}
}

func (o *Openings) prepareRootStart(
	ctx context.Context,
	cmd StartCommand,
) (rootStartPreparation, error) {
	message, err := MaterializeUserMessage(cmd.Input)
	if err != nil {
		return rootStartPreparation{}, err
	}
	sess, effectiveSelection, err := o.resolveSessionSelection(ctx, cmd)
	if err != nil {
		return rootStartPreparation{}, err
	}
	cmd.ModelSelection = effectiveSelection
	if cmd.MaxModelCalls == 0 {
		cmd.MaxModelCalls = sess.Defaults().MaxModelCalls
	}
	if cmd.backgroundLimit > 0 && (cmd.MaxModelCalls == 0 || cmd.backgroundLimit < cmd.MaxModelCalls) {
		cmd.MaxModelCalls = cmd.backgroundLimit
	}
	draft := RootExecutionStart{
		ChatOrigin:               cmd.chatOrigin(),
		ModelSelection:           effectiveSelection,
		Options:                  cmd.Options,
		InterruptTypes:           cmd.Capabilities.InterruptTypes,
		ChildRunAdmissionEnabled: cmd.Capabilities.ChildRuns,
		RestrictedTools:          cmd.restrictedTools,
	}
	if err := draft.validateTerms(); err != nil {
		return rootStartPreparation{}, err
	}
	return rootStartPreparation{
		command: cmd, session: sess, draft: draft,
		message: message, openingUserText: strings.TrimSpace(message.Text()),
	}, nil
}

func (o *Openings) resolveOpeningError(ctx context.Context, sessionID identity.SessionID, err error) error {
	if !errors.Is(err, run.ErrSessionBusy) {
		return err
	}
	if conflict, lookupErr := o.activeRootConflict(ctx, sessionID); lookupErr == nil && conflict != nil {
		return conflict
	}
	return err
}

func (o *Openings) resolveSessionSelection(
	ctx context.Context,
	cmd StartCommand,
) (session.Session, flamemodel.Selection, error) {
	sess, err := o.resolveSession(ctx, cmd)
	if err != nil {
		return session.Session{}, flamemodel.Selection{}, err
	}
	if err := o.sessionCreator.CheckProjectWork(ctx, sess.Project()); err != nil {
		return session.Session{}, flamemodel.Selection{}, err
	}
	effective := cmd.ModelSelection
	if !effective.Configured() {
		effective = sess.Defaults().EffectiveModel(o.sessionCreator.DefaultModelSelection())
	}
	if err := effective.ValidateExact(); err != nil {
		return session.Session{}, flamemodel.Selection{}, fmt.Errorf("runs: effective model selection: %w", err)
	}
	if err := o.AdmitSelection(ctx, effective, cmd.chatOrigin()); err != nil {
		return session.Session{}, flamemodel.Selection{}, err
	}
	return sess, effective, nil
}

func (o *Openings) resolveSession(
	ctx context.Context,
	cmd StartCommand,
) (session.Session, error) {
	if cmd.NewSession != nil {
		return o.sessionCreator.PrepareOpening(ctx, *cmd.NewSession)
	}
	return o.sessionReader.Get(ctx, cmd.SessionID)
}

func (o *Openings) claimFreshRun(ctx context.Context, sessionID identity.SessionID, cwd string) (ownership.RunAdmission, error) {
	runAdmission, ok, leaseErr := o.admission.AcquireRun(ctx, sessionID, cwd)
	if leaseErr != nil {
		return ownership.RunAdmission{}, leaseErr
	}
	conflict, err := o.activeRootConflict(ctx, sessionID)
	if err != nil {
		runAdmission.Discard()
		return ownership.RunAdmission{}, err
	}
	if conflict != nil {
		runAdmission.Discard()
		return ownership.RunAdmission{}, conflict
	}
	if !ok {
		return ownership.RunAdmission{}, ErrAdmissionBusy
	}
	return runAdmission, nil
}

func (o *Openings) activeRootConflict(ctx context.Context, sessionID identity.SessionID) (*ActiveRunConflictError, error) {
	root, err := o.rootRuns.ActiveRoot(ctx, sessionID)
	if err != nil || root == nil {
		return nil, err
	}
	return &ActiveRunConflictError{Root: *root}, nil
}
