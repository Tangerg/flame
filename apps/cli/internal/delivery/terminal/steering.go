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
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type steerDesk struct {
	runtime   Runtime
	workbench *workbench.Store
	queue     *workbench.Queue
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
	switch {
	case err == nil:
		item := admitted.UserItemID
		if admitted.Retired {
			item = ""
		}
		err = s.workbench.AcknowledgeSteer(steer.Target.SessionID, steer.ID, item)
		s.report(workbenchSteerOutbox, err)
		if err == nil {
			// The Run may have read it, or ended, before this answer came.
			s.follow()
		}
	case errors.Is(err, mutation.ErrOutcomeUnknown):
		s.notices.warn("it is not known whether the run got your message: " + err.Error())
	default:
		refused := []workbench.Steer{{PendingSteer: steer}}
		if errors.Is(err, protocol.ErrRunStopping) || !s.canQueue(steer) {
			s.takeBack(refused)
		} else {
			s.enqueue(refused)
		}
		s.present()
	}
	s.goOn()
}

// A rejection can arrive after another client has started the next Run
// or replaced the history. Only the original Run can release this input.
func (s *steerDesk) canQueue(steer workbench.PendingSteer) bool {
	if steer.Key() != s.session.Info.Key() {
		return false
	}
	run, found := s.session.RunByID(steer.Target.RunID)
	if !found || run.Stopping || conversation.OutcomeOf(run).Kind == runoutcome.Canceled {
		return false
	}
	return run.ID != s.session.Info.ActiveRootID || !s.runs.stopUnconfirmed()
}

type steerDelivery struct {
	steer    workbench.Steer
	delivery protocol.Delivery
}

// follow reports whether the view settled an outstanding lookup. A watch
// may already include an input by the time its command returns the item ID.
func (s *steerDesk) follow() bool {
	var known []steerDelivery
	var missing []workbench.Steer
	for _, steer := range s.workbench.Steers(s.session.Info.ID) {
		if steer.UserItemID == "" {
			continue
		}
		if steer.Key() != s.session.Info.Key() {
			// A replacement history cannot receive a previous Run's input.
			s.finish([]workbench.Steer{steer}, nil)
			continue
		}
		if delivery, ok := s.session.Delivery(steer.UserItemID); ok {
			known = append(known, steerDelivery{steer, delivery})
		} else {
			missing = append(missing, steer)
		}
	}
	s.decide(known)
	if len(missing) == 0 {
		return s.tasks.operations.Cancel(steerReadOperation)
	}
	s.resolve(missing)
	return false
}

func (s *steerDesk) decide(results []steerDelivery) {
	var read, stopped, missed []workbench.Steer
	for _, result := range results {
		switch result.delivery.Disposition {
		case protocol.InputApplied:
			read = append(read, result.steer)
		case protocol.InputNotApplied:
			if result.delivery.Reason == stoppedBeforeReading {
				stopped = append(stopped, result.steer)
			} else {
				missed = append(missed, result.steer)
			}
		}
	}
	if len(read) > 0 {
		s.finish(read, nil)
	}
	if len(stopped) > 0 {
		s.takeBack(stopped)
	}
	if len(missed) > 0 {
		s.enqueue(missed)
	}
	s.present()
}

// resolve holds the next prompt back until it is known which messages go first.
func (s *steerDesk) resolve(steers []workbench.Steer) {
	s.tasks.sessionSettlement(steerReadOperation, func(ctx context.Context) ([]steerDelivery, error) {
		deliveries := make([]steerDelivery, len(steers))
		for i, steer := range steers {
			delivery, err := retry.UntilReached(func(ctx context.Context) (protocol.Delivery, error) {
				return s.runtime.ReadInputDelivery(ctx, protocol.GetInputRequest{SessionKey: steer.Key(), UserItemID: steer.UserItemID})
			})(ctx)
			if err != nil {
				return nil, err
			}
			deliveries[i] = steerDelivery{steer, delivery}
		}
		return deliveries, nil
	}, func(deliveries []steerDelivery, err error) {
		if err != nil {
			warnFailed(s.notices, "find out whether the run read your message", err)
			s.goOn()
			return
		}
		s.decide(deliveries)
		s.goOn()
	})
}

// goOn finishes the end of a Run that had to wait for its messages.
func (s *steerDesk) goOn() {
	if !s.runs.sending() {
		s.runs.settleObservedRun()
	}
}

// stoppedBeforeReading is the Runtime's reason for a message whose Run the
// user has stopped.
const stoppedBeforeReading = "cancelled"

// undecided reports a message that can still turn out to be the next prompt.
func (s *steerDesk) undecided() bool {
	return s.tasks.operations.Active(steerRunOperation) || s.tasks.operations.Active(steerReadOperation)
}

func (s *steerDesk) enqueue(steers []workbench.Steer) {
	s.report(workbenchSteerOutbox, s.queue.EnqueueUnread(s.session.Info.ID, steers, s.options()))
	s.runs.syncQueue()
}

func (s *steerDesk) takeBack(steers []workbench.Steer) {
	if !s.composer.vacant() {
		if s.finish(steers, nil) == nil {
			s.notices.tell("the agent did not read your last message, it is in the history")
		}
		return
	}
	messages := make([]authoring.Message, len(steers))
	for i, steer := range steers {
		messages[i] = steer.Message
	}
	draft := authoring.Join(messages...)
	if s.finish(steers, &draft) == nil {
		s.composer.replaceDraft(draft)
	}
}

func (s *steerDesk) finish(steers []workbench.Steer, draft *authoring.Message) error {
	id := s.session.Info.ID
	apply := func() error { return s.workbench.FinishSteers(id, steers, draft) }
	var err error
	if draft == nil {
		err = apply()
	} else {
		err = s.composer.commitAuthoring(apply)
	}
	s.report(workbenchSteerOutbox, err)
	return err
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
