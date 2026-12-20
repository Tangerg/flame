package terminal

import (
	"context"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type steerDesk struct {
	receipts     steerReceipts
	runtime      Runtime
	workbench    *workbench.Store
	replayPolicy mutation.ReplayPolicy
	composer     *promptComposer
	session      *sessionState
	runs         *runs
	tasks        taskRunner

	notify         func(string)
	report         func(workbenchConcern, error)
	drainQueue     func() bool
	readTranscript func(context.Context, string) (conversation.SessionSnapshot, error)
}

func (s *steerDesk) steerRequest(instruction string) (authoring.SteerDraft, workbench.Draft, error) {
	if strings.TrimSpace(instruction) == "" {
		return authoring.SteerDraft{}, workbench.Draft{}, errors.New("/steer needs a non-empty instruction")
	}
	observed := s.runs.conversation()
	runID, segmentID := observed.RunID(), observed.SegmentID()
	if runID == "" || segmentID == "" || observed.Phase() != conversation.Running {
		return authoring.SteerDraft{}, workbench.Draft{}, errors.New("no observed run segment is available to steer")
	}
	draft, err := editorDraft(s.composer.Controller())
	if err != nil {
		return authoring.SteerDraft{}, workbench.Draft{}, err
	}
	message := draft.WithText(instruction)
	if err := s.composer.validate(message); err != nil {
		return authoring.SteerDraft{}, workbench.Draft{}, err
	}
	request := authoring.SteerDraft{SteerTarget: authoring.SteerTarget{CommandID: mutation.NewCommandID(), RunID: runID, HistoryID: s.session.current.HistoryID}, Message: message}
	return request, draft, nil
}

func (s *steerDesk) steerRun(instruction string) error {
	request, sourceDraft, err := s.steerRequest(instruction)
	if err != nil {
		return err
	}
	if err := s.composer.saveDraft(sourceDraft); err != nil {
		s.report(workbenchDraft, err)
		return fmt.Errorf("steer blocked: save command draft: %w", err)
	}
	s.report(workbenchDraft, nil)
	for _, slot := range []operationSlot{inputPreparationOperation, steerRunOperation} {
		if s.tasks.operations.Active(slot) {
			return slot.busy()
		}
	}
	key := s.session.current.Key()
	observed := s.runs.conversation().SegmentID()
	type preparedSteer struct {
		input     *workbench.PreparedAttachments
		condition string
	}
	started := s.tasks.sessionFence(inputPreparationOperation, func(ctx context.Context) (preparedSteer, error) {
		detail, err := s.runtime.GetRun(ctx, protocol.GetRunRequest{SessionKey: key, RunID: request.RunID})
		if err != nil {
			return preparedSteer{}, err
		}
		action := detail.Run.Actions.Steer
		if !action.Allowed || action.Condition == nil {
			return preparedSteer{}, fmt.Errorf("root cannot receive input: %s", action.Reason)
		}
		input, err := preparePromptInput(s.runtime, s.workbench, request.Message)(ctx)
		return preparedSteer{input, action.Condition.Token}, err
	}, func(prepared preparedSteer, prepareErr error) {
		if prepareErr != nil {
			s.notify("prepare steer input: " + prepareErr.Error())
			s.drainQueue()
			return
		}
		current, err := s.composer.message()
		if err != nil || !current.Equal(sourceDraft.Message) {
			s.notify("steer preparation canceled because the draft changed")
			s.drainQueue()
			return
		}
		if s.session.current.Key() != key || s.runs.conversation().SegmentID() != observed {
			s.notify("steer preparation canceled because the running turn changed")
			s.drainQueue()
			return
		}
		request.Condition = prepared.condition
		if err := s.deliverPreparedSteer(request, sourceDraft.Message, prepared.input); err != nil {
			s.notify(err.Error())
			s.drainQueue()
		}
	},
	)
	if !started {
		return errors.New("another input preparation is already running")
	}
	return nil
}

func (s *steerDesk) deliverPreparedSteer(request authoring.SteerDraft, sourceDraft authoring.Message, input *workbench.PreparedAttachments) error {
	sessionID := s.session.current.ID
	var pending workbench.PendingSteer
	err := s.composer.commitAuthoring(func() error {
		var err error
		pending, err = runworkflow.StageSteer(s.workbench, sessionID, request, sourceDraft, s.replayPolicy, input)
		return err
	})
	if err != nil {
		s.report(workbenchSteerOutbox, fmt.Errorf("save steer command journal: %w", err))
		return err
	}
	s.report(workbenchSteerOutbox, nil)
	s.composer.replaceDraft(authoring.Message{})
	s.receipts.track(pending)

	if !s.deliverPending(pending) {
		s.receipts.remove(pending)
		if err := s.rejectSteer(pending); err != nil {
			return fmt.Errorf("%w: recover original attachments: %w", steerRunOperation.busy(), err)
		}
		return steerRunOperation.busy()
	}
	return nil
}

func (s *steerDesk) deliverPending(pending workbench.PendingSteer) bool {
	return s.tasks.sessionSettlement(steerRunOperation,
		func(ctx context.Context) (runworkflow.SteerResult, error) {
			return runworkflow.DeliverSteer(
				ctx, s.runtime, s.workbench, pending, s.replayPolicy,
			)
		},
		func(result runworkflow.SteerResult, deliveryErr error) {
			s.settleSteer(result, deliveryErr)
		},
	)
}

func (s *steerDesk) settleSteer(result runworkflow.SteerResult, deliveryErr error) {
	switch result.Outcome() {
	case mutation.Confirmed:
		s.receipts.confirm(result)
		if result.Retired() {
			s.notify(retiredSteerNotice(result))
		} else {
			s.presentSteerReceipts()
		}
		if err := s.acknowledgeSteer(result.Pending); err != nil {
			s.notify("steer accepted; local settlement pending: " + err.Error())
			return
		}
	case mutation.Rejected:
		s.receipts.remove(result.Pending)
		if err := s.rejectSteer(result.Pending); err != nil {
			s.notify("steer attachment recovery pending · " + err.Error())
			return
		}
		s.notify("steer run failed: " + deliveryErr.Error())
	case mutation.Unknown:
		s.report(workbenchSteerOutbox, pendingInputIssue(result.Pending.CommandID(), deliveryErr))
	default:
		s.notify("steer settlement returned an invalid outcome")
	}
}

func retiredSteerNotice(result runworkflow.SteerResult) string {
	return "steer acceptance recorded · original run was removed · " + result.UserItemID()
}

func (s *steerDesk) acknowledgeSteer(pending workbench.PendingSteer) error {
	if err := s.workbench.AcknowledgePendingSteer(pending.SessionID(), pending.CommandID()); err != nil {
		s.report(workbenchSteerOutbox, fmt.Errorf("settle accepted steer command: %w", err))
		return fmt.Errorf("retire accepted steer command: %w", err)
	}
	s.report(workbenchSteerOutbox, nil)
	return nil
}

func (s *steerDesk) rejectSteer(pending workbench.PendingSteer) error {
	current, err := s.composer.unsentDraft()
	if err != nil {
		return fmt.Errorf("read composer for attachment recovery: %w", err)
	}
	var recovered []authoring.PlacedAttachment
	err = s.composer.commitAuthoring(func() error {
		var err error
		recovered, err = s.workbench.RejectPendingSteer(pending.SessionID(), pending.CommandID(), current)
		return err
	})
	if err != nil {
		err = fmt.Errorf("restore attachments for refused steer: %w", err)
		s.report(workbenchSteerOutbox, err)
		return err
	}
	s.report(workbenchDraft, nil)
	s.report(workbenchSteerOutbox, nil)
	if len(recovered) != 0 {
		editor := s.composer.draftEditor().Controller()
		at := draftEnd(editor.Text())
		for _, file := range recovered {
			editor.ReplaceElement(at.Line, at.Byte, at.Byte, fileSpec(file.Attachment, file.SpaceAfter))
			at = editor.Cursor()
		}
		restoreDraftSelection(editor, current.Selection)
	}
	return nil
}
