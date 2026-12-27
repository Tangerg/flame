package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type steerDesk struct {
	runtime   Runtime
	workbench *workbench.Store
	composer  *promptComposer
	session   *sessionState
	runs      *runs
	tasks     taskRunner
	view      *queueView
	options   func() authoring.RunOptions

	notices notices
	report  func(workbenchConcern, error)
}

func (s *steerDesk) steerRun(instruction string) error {
	if strings.TrimSpace(instruction) == "" {
		return errors.New("/steer needs a non-empty instruction")
	}
	target := authoring.SteerTarget{
		SessionID: s.session.Info.ID, HistoryID: s.session.Info.HistoryID,
		RunID: s.session.runID(), Condition: s.session.steerCondition(),
	}
	if target.Condition == "" {
		return errors.New("nothing is running")
	}
	source, err := editorDraft(s.composer.Controller())
	if err != nil {
		return err
	}
	message := source.WithText(instruction)
	if err := s.composer.validate(message); err != nil {
		return err
	}
	if err := s.composer.saveDraft(source); err != nil {
		s.report(workbenchDraft, err)
		return fmt.Errorf("steer blocked: save command draft: %w", err)
	}
	s.report(workbenchDraft, nil)
	if s.tasks.operations.Active(steerRunOperation) || !s.tasks.sessionSettlement(inputPreparationOperation,
		func(ctx context.Context) ([]protocol.InputBlock, error) {
			return s.runtime.CaptureAttachments(ctx, message, retry.Once)
		},
		func(attachments []protocol.InputBlock, err error) {
			if err == nil {
				err = s.send(workbench.PendingSteer{
					Command: s.runtime.NewCommand(), Target: target, Message: message, Uploaded: attachments,
				}, source.Message)
			}
			if err != nil {
				s.notices.warn("not sent: " + err.Error())
			}
		},
	) {
		return errors.New("your last message is still being sent")
	}
	return nil
}

func (s *steerDesk) send(steer workbench.PendingSteer, source authoring.Message) error {
	current, err := s.composer.message()
	if err != nil {
		return err
	}
	if !current.Equal(source) {
		return errors.New("the draft changed")
	}
	if err := s.composer.commitAuthoring(func() error { return s.workbench.StageSteer(steer) }); err != nil {
		s.report(workbenchSteerOutbox, err)
		return err
	}
	s.report(workbenchSteerOutbox, nil)
	s.composer.replaceDraft(authoring.Message{})
	s.deliver(steer, runworkflow.Steer)
	return nil
}

// deliverSaved goes on with a message that an earlier visit left on its way.
func (s *steerDesk) deliverSaved() {
	if steer, found := s.workbench.PendingSteer(s.session.Info.ID); found && !s.tasks.operations.Active(steerRunOperation) {
		s.deliver(steer, runworkflow.ResumeSteer)
	}
}

func (s *steerDesk) deliver(pending workbench.PendingSteer, send func(context.Context, runworkflow.Commands, workbench.PendingSteer) (runworkflow.Admission, error)) {
	s.present()
	s.tasks.sessionSettlement(steerRunOperation, func(ctx context.Context) (runworkflow.Admission, error) {
		return send(ctx, s.runtime, pending)
	}, func(admitted runworkflow.Admission, err error) { s.settle(pending, admitted, err) })
}

func (s *steerDesk) settle(steer workbench.PendingSteer, admitted runworkflow.Admission, err error) {
	if errors.Is(err, mutation.ErrOutcomeUnknown) {
		s.notices.warn("it is not known whether the run got your message: " + err.Error())
		s.goOn()
		return
	}
	var reply *workbench.SteerReply
	switch {
	case err != nil:
		reply = &workbench.SteerReply{Refused: true}
	case !admitted.Retired:
		reply = &workbench.SteerReply{UserItemID: admitted.UserItemID}
	}
	if s.record(steerRunOperation, func() error {
		return s.workbench.RecordSteerReply(steer.Target.SessionID, steer.ID, reply)
	}) {
		s.follow()
		s.goOn()
	}
}

// Keep the operation's place while the workbench is unavailable.
// Only the local commit needs to be repeated.
func (s *steerDesk) record(slot operationSlot, commit func() error) bool {
	err := commit()
	s.report(workbenchSteerOutbox, err)
	if err == nil {
		return true
	}
	s.runs.retryAuthoringSettlement(slot, commit, func() {
		s.report(workbenchSteerOutbox, nil)
		s.follow()
		s.goOn()
	})
	return false
}

// follow reports whether the view settled an outstanding lookup.
func (s *steerDesk) follow() bool { return s.reconcile(nil) }

func (s *steerDesk) reconcile(found map[string]protocol.Delivery) bool {
	defer s.present()
	replaced := s.tasks.operations.Cancel(steerReadOperation)
	result := s.workbench.ResolveSteers(s.session.View, found)
	if result.Ready() {
		options := s.options()
		if !s.record(steerReadOperation, func() error { return s.finish(result, options) }) {
			return false
		}
	}
	if len(result.Missing) == 0 {
		return replaced
	}
	s.tasks.sessionSettlement(steerReadOperation, func(ctx context.Context) (map[string]protocol.Delivery, error) {
		deliveries := make(map[string]protocol.Delivery, len(result.Missing))
		for _, request := range result.Missing {
			delivery, err := retry.UntilReached(func(ctx context.Context) (protocol.Delivery, error) {
				return s.runtime.ReadInputDelivery(ctx, request)
			})(ctx)
			if err != nil {
				return nil, err
			}
			deliveries[request.UserItemID] = delivery
		}
		return deliveries, nil
	}, func(deliveries map[string]protocol.Delivery, err error) {
		if err != nil {
			warnFailed(s.notices, "find out whether the run read your message", err)
		} else {
			s.reconcile(deliveries)
		}
		s.goOn()
	})
	return false
}

// goOn finishes the end of a Run that had to wait for its messages.
func (s *steerDesk) goOn() {
	if !s.runs.sending() {
		s.runs.settleObservedRun()
	}
}

// undecided reports a message that can still turn out to be the next prompt.
func (s *steerDesk) undecided() bool {
	return s.tasks.operations.Active(steerRunOperation) || s.tasks.operations.Active(steerReadOperation)
}

func (s *steerDesk) finish(result workbench.SteerSettlement, options authoring.RunOptions) error {
	// A draft may have appeared since a previous write failed.
	draft, combineErr := result.ReturnedDraft()
	if draft != nil && s.composer.vacant() {
		if err := s.composer.commitAuthoring(func() error {
			return s.workbench.FinishSteers(result, draft, options)
		}); err != nil {
			return err
		}
		s.composer.replaceDraft(*draft)
	} else {
		if err := s.workbench.FinishSteers(result, nil, options); err != nil {
			return err
		}
		if combineErr != nil {
			s.notices.warn("unread instructions are in the input history (" + combineErr.Error() + ")")
		} else if draft != nil {
			s.notices.tell("the agent did not read your last message, it is in the history")
		}
	}
	s.runs.syncQueue()
	return nil
}

func (s *steerDesk) present() {
	var messages []authoring.Message
	for _, steer := range s.workbench.Steers(s.session.Info.ID) {
		if steer.Key() == s.session.Info.Key() {
			messages = append(messages, steer.Message)
		}
	}
	s.view.SetSteering(messages)
}
