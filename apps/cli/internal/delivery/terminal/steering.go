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
	key       protocol.SessionKey
	commandID authoring.CommandID
	runID     string
	message   authoring.Message
	// userItemID is empty until the Runtime has accepted the message.
	userItemID string
}

type steerDesk struct {
	unread       []unreadSteer
	runtime      Runtime
	workbench    *workbench.Store
	queue        *workbench.Queue
	replayPolicy mutation.ReplayPolicy
	composer     *promptComposer
	session      *sessionState
	runs         *runs
	tasks        taskRunner
	view         *queueView
	options      func() authoring.RunOptions

	notify func(string)
	report func(workbenchConcern, error)
}

func (s *steerDesk) steerRequest(instruction string) (authoring.SteerDraft, workbench.Draft, error) {
	if strings.TrimSpace(instruction) == "" {
		return authoring.SteerDraft{}, workbench.Draft{}, errors.New("/steer needs a non-empty instruction")
	}
	observed := s.runs.conversation()
	runID, condition := observed.RunID(), observed.SteerCondition()
	if condition == "" {
		return authoring.SteerDraft{}, workbench.Draft{}, errors.New("nothing is running")
	}
	draft, err := editorDraft(s.composer.Controller())
	if err != nil {
		return authoring.SteerDraft{}, workbench.Draft{}, err
	}
	message := draft.WithText(instruction)
	if err := s.composer.validate(message); err != nil {
		return authoring.SteerDraft{}, workbench.Draft{}, err
	}
	request := authoring.SteerDraft{SteerTarget: authoring.SteerTarget{CommandID: mutation.NewCommandID(), RunID: runID, Condition: condition, HistoryID: s.session.current.HistoryID}, Message: message}
	return request, draft, nil
}

func (s *steerDesk) steerRun(instruction string) error {
	request, source, err := s.steerRequest(instruction)
	if err != nil {
		return err
	}
	if err := s.composer.saveDraft(source); err != nil {
		s.report(workbenchDraft, err)
		return fmt.Errorf("steer blocked: save command draft: %w", err)
	}
	s.report(workbenchDraft, nil)
	if s.tasks.operations.Active(steerRunOperation) || !s.tasks.sessionSettlement(inputPreparationOperation,
		preparePromptInput(s.runtime, s.workbench, request.Message),
		func(prepared *workbench.PreparedAttachments, err error) {
			if err == nil {
				err = s.send(request, source.Message, prepared)
			}
			if err != nil {
				s.notify("not sent: " + err.Error())
			}
		},
	) {
		return errors.New("your last message is still being sent")
	}
	return nil
}

func (s *steerDesk) send(request authoring.SteerDraft, source authoring.Message, input *workbench.PreparedAttachments) error {
	current, err := s.composer.message()
	if err != nil {
		return err
	}
	if !current.Equal(source) {
		return errors.New("the draft changed")
	}
	var pending workbench.PendingSteer
	if err := s.composer.commitAuthoring(func() error {
		var err error
		pending, err = runworkflow.StageSteer(s.workbench, s.session.current.ID, request, source, s.replayPolicy, input)
		return err
	}); err != nil {
		s.report(workbenchSteerOutbox, fmt.Errorf("save steer command journal: %w", err))
		return err
	}
	s.report(workbenchSteerOutbox, nil)
	s.composer.replaceDraft(authoring.Message{})
	s.deliver(pending)
	return nil
}

// deliverSaved goes on with a message that an earlier visit left on its way.
func (s *steerDesk) deliverSaved() {
	if pending, found := s.workbench.PendingSteer(s.session.current.ID); found && !s.tasks.operations.Active(steerRunOperation) {
		s.deliver(pending)
	}
}

func (s *steerDesk) deliver(pending workbench.PendingSteer) {
	target := pending.Target()
	steer := unreadSteer{
		key:       protocol.SessionKey{SessionID: pending.SessionID(), HistoryID: target.HistoryID},
		commandID: pending.CommandID(), runID: target.RunID, message: pending.Message(),
	}
	s.forget(steer)
	s.unread = append(s.unread, steer)
	s.present()
	s.tasks.sessionSettlement(steerRunOperation, func(ctx context.Context) (runworkflow.AcceptedSteer, error) {
		return runworkflow.DeliverSteer(ctx, s.runtime, s.workbench, pending, s.replayPolicy)
	}, func(accepted runworkflow.AcceptedSteer, err error) { s.settle(steer, accepted, err) })
}

func (s *steerDesk) settle(steer unreadSteer, accepted runworkflow.AcceptedSteer, err error) {
	switch {
	case err == nil:
		s.accept(steer, accepted)
	case mutation.OutcomeUnknown(err):
		s.forget(steer)
		s.present()
		s.report(workbenchSteerOutbox, fmt.Errorf("the message to the run is not confirmed: %w", err))
	default:
		s.returnUnread([]unreadSteer{steer}, errors.Is(err, protocol.ErrRunStopping) || s.stopped(steer.runID))
	}
	s.goOn()
}

func (s *steerDesk) accept(steer unreadSteer, accepted runworkflow.AcceptedSteer) {
	s.acknowledge(steer)
	at := s.index(steer)
	if at < 0 {
		return
	}
	if accepted.Retired {
		s.forget(steer)
		s.present()
		return
	}
	s.unread[at].userItemID = accepted.UserItemID
	// The Run can have read it, or ended, before this answer came.
	s.resolve(s.accepted())
}

func (s *steerDesk) acknowledge(steer unreadSteer) {
	if pending, found := s.workbench.PendingSteer(steer.key.SessionID); !found || pending.CommandID() != steer.commandID {
		return
	}
	err := s.workbench.AcknowledgePendingSteer(steer.key.SessionID, steer.commandID)
	if err != nil {
		err = fmt.Errorf("settle accepted steer command: %w", err)
	}
	s.report(workbenchSteerOutbox, err)
}

// stopped reports that the user ended the Run, so its messages end with it.
func (s *steerDesk) stopped(runID string) bool {
	current, found := s.runs.conversation().CurrentRun()
	return found && current.ID == runID && (s.runs.stopping() || current.Stopping || current.Outcome.Kind == runoutcome.Canceled)
}

// follow drops what the snapshot shows as read, and asks for the fate of what
// it no longer holds as pending.
func (s *steerDesk) follow(snapshot conversation.SessionSnapshot) {
	var gone []unreadSteer
	for _, steer := range s.accepted() {
		at := slices.IndexFunc(snapshot.Deliveries, func(delivery protocol.Delivery) bool { return delivery.UserItemID == steer.userItemID })
		switch {
		case at < 0:
			gone = append(gone, steer)
		case snapshot.Deliveries[at].Disposition == protocol.InputApplied:
			s.forget(steer)
		}
	}
	s.present()
	s.resolve(gone)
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
			s.notify("could not find out whether the run read your message: " + err.Error())
			s.goOn()
			return
		}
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
			if err := s.queue.EnqueueUnread(steer.key.SessionID, steer.commandID, steer.message, s.options()); err != nil {
				s.report(workbenchSteerOutbox, fmt.Errorf("keep the unread message: %w", err))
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
		s.notify("the agent did not read your last message, it is in the history")
		return
	}
	if err := s.composer.recoverDraft(authoring.Join(messages...)); err != nil {
		s.report(workbenchDraft, err)
	}
}

func (s *steerDesk) index(steer unreadSteer) int {
	return slices.IndexFunc(s.unread, func(other unreadSteer) bool { return other.commandID == steer.commandID })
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
