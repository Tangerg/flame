package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"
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

// unreadSteer is a message on its way to a Run that has not read it yet.
type unreadSteer struct {
	key     protocol.SessionKey
	command mutation.CommandID
	runID   string
	message authoring.Message
	// userItemID is empty until the Runtime has accepted the message.
	userItemID string
}

type steerDesk struct {
	unread    []unreadSteer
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
	session, observed := s.session.current, s.runs.conversation()
	target := authoring.SteerTarget{
		SessionID: session.ID, HistoryID: session.HistoryID, RunID: observed.RunID(), Condition: observed.SteerCondition(),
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
			return s.runtime.CaptureAttachments(ctx, message)
		},
		func(attachments []protocol.InputBlock, err error) {
			if err == nil {
				err = s.send(workbench.PendingSteer{
					Command: s.runtime.NewCommand(), Target: target, Message: message, Attachments: attachments,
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
	if steer, found := s.workbench.PendingSteer(s.session.current.ID); found && !s.tasks.operations.Active(steerRunOperation) {
		s.deliver(steer, runworkflow.ResumeSteer)
	}
}

func (s *steerDesk) deliver(pending workbench.PendingSteer, send func(context.Context, runworkflow.Commands, workbench.PendingSteer) (runworkflow.Admission, error)) {
	target := pending.Target
	steer := unreadSteer{
		key:     protocol.SessionKey{SessionID: target.SessionID, HistoryID: target.HistoryID},
		command: pending.ID, runID: target.RunID, message: pending.Message,
	}
	s.forget(steer)
	s.unread = append(s.unread, steer)
	s.present()
	s.tasks.sessionSettlement(steerRunOperation, func(ctx context.Context) (runworkflow.Admission, error) {
		return send(ctx, s.runtime, pending)
	}, func(admitted runworkflow.Admission, err error) { s.settle(steer, admitted, err) })
}

func (s *steerDesk) settle(steer unreadSteer, admitted runworkflow.Admission, err error) {
	switch {
	case err == nil:
		s.accept(steer, admitted)
	case errors.Is(err, mutation.ErrOutcomeUnknown):
		s.forget(steer)
		s.present()
		s.notices.warn("it is not known whether the run got your message: " + err.Error())
	default:
		s.returnUnread([]unreadSteer{steer}, errors.Is(err, protocol.ErrRunStopping) || s.stopped(steer.runID))
	}
	s.goOn()
}

func (s *steerDesk) accept(steer unreadSteer, admitted runworkflow.Admission) {
	s.acknowledge(steer)
	at := s.index(steer)
	if at < 0 {
		return
	}
	if admitted.Retired {
		s.forget(steer)
		s.present()
		return
	}
	s.unread[at].userItemID = admitted.UserItemID
	// The Run can have read it, or ended, before this answer came.
	s.resolve(s.accepted())
}

func (s *steerDesk) acknowledge(steer unreadSteer) {
	s.report(workbenchSteerOutbox, s.workbench.AcknowledgeSteer(steer.key.SessionID, steer.command))
}

// stopped reports that the user ended the Run, so its messages end with it.
func (s *steerDesk) stopped(runID string) bool {
	current, found := s.runs.conversation().CurrentRun()
	return found && current.ID == runID && (s.runs.stopping() || current.Outcome.Kind == runoutcome.Canceled)
}

// follow decides every message that the snapshot shows, and asks for the fate
// of one that it does not.
func (s *steerDesk) follow(snapshot conversation.SessionSnapshot) {
	var shown, missing []unreadSteer
	var deliveries []protocol.Delivery
	for _, steer := range s.accepted() {
		at := slices.IndexFunc(snapshot.Deliveries, func(delivery protocol.Delivery) bool { return delivery.UserItemID == steer.userItemID })
		if at < 0 {
			missing = append(missing, steer)
			continue
		}
		shown, deliveries = append(shown, steer), append(deliveries, snapshot.Deliveries[at])
	}
	s.decide(shown, deliveries)
	s.resolve(missing)
}

func (s *steerDesk) decide(steers []unreadSteer, deliveries []protocol.Delivery) {
	var refused []unreadSteer
	stopped := false
	for i, steer := range steers {
		switch deliveries[i].Disposition {
		case protocol.InputApplied:
			s.forget(steer)
		case protocol.InputNotApplied:
			refused = append(refused, steer)
			stopped = stopped || deliveries[i].Reason == stoppedBeforeReading
		}
	}
	s.returnUnread(refused, stopped)
}

// resolve holds the next prompt back until it is known which messages go first.
func (s *steerDesk) resolve(steers []unreadSteer) {
	if len(steers) == 0 {
		return
	}
	s.tasks.sessionSettlement(steerReadOperation, func(ctx context.Context) ([]protocol.Delivery, error) {
		deliveries := make([]protocol.Delivery, len(steers))
		for i, steer := range steers {
			delivery, err := retry.UntilReached(func(ctx context.Context) (protocol.Delivery, error) {
				return s.runtime.ReadInputDelivery(ctx, protocol.GetInputRequest{SessionKey: steer.key, UserItemID: steer.userItemID})
			})(ctx)
			if err != nil {
				return nil, err
			}
			deliveries[i] = delivery
		}
		return deliveries, nil
	}, func(deliveries []protocol.Delivery, err error) {
		if err != nil {
			for _, steer := range steers {
				s.forget(steer)
			}
			s.present()
			warnFailed(s.notices, "find out whether the run read your message", err)
			s.goOn()
			return
		}
		s.decide(steers, deliveries)
		s.goOn()
	})
}

// goOn finishes the end of a Run that had to wait for its messages.
func (s *steerDesk) goOn() {
	if !s.runs.following() {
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

// returnUnread keeps what the agent did not read. It becomes the next prompt,
// unless the user has stopped the Run and with it whatever was on its way.
func (s *steerDesk) returnUnread(steers []unreadSteer, stopped bool) {
	if len(steers) == 0 {
		s.present()
		return
	}
	if stopped {
		s.takeBack(steers)
	} else {
		for _, steer := range slices.Backward(steers) {
			if err := s.queue.EnqueueUnread(steer.key.SessionID, steer.command, steer.message, s.options()); err != nil {
				s.report(workbenchSteerOutbox, err)
				continue
			}
			s.forget(steer)
		}
	}
	s.runs.syncQueue()
	s.present()
}

func (s *steerDesk) takeBack(steers []unreadSteer) {
	messages := make([]authoring.Message, len(steers))
	for i, steer := range steers {
		messages[i] = steer.message
		s.acknowledge(steer)
		s.forget(steer)
	}
	if !s.composer.vacant() {
		s.notices.tell("the agent did not read your last message, it is in the history")
		return
	}
	_ = s.composer.recoverDraft(authoring.Join(messages...))
}

func (s *steerDesk) index(steer unreadSteer) int {
	return slices.IndexFunc(s.unread, func(other unreadSteer) bool { return other.command == steer.command })
}

func (s *steerDesk) forget(steer unreadSteer) {
	if at := s.index(steer); at >= 0 {
		s.unread = slices.Delete(s.unread, at, at+1)
	}
}

func (s *steerDesk) accepted() []unreadSteer {
	var steers []unreadSteer
	for _, steer := range s.unread {
		if steer.key == s.session.current.Key() && steer.userItemID != "" {
			steers = append(steers, steer)
		}
	}
	return steers
}

func (s *steerDesk) present() {
	var messages []authoring.Message
	for _, steer := range s.unread {
		if steer.key == s.session.current.Key() {
			messages = append(messages, steer.message)
		}
	}
	s.view.SetSteering(messages)
}
