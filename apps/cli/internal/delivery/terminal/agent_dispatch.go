package terminal

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// agentDelivery keeps the queue of a session going that is not open. A queue at
// rest has none until the user writes to it.
type agentDelivery struct {
	slot   operationSlot
	attach *agentDashboard
	queue  queueProgress
}

func newAgentDelivery(queue queueProgress) *agentDelivery {
	return &agentDelivery{slot: exclusiveSlot("agent dispatch"), queue: queue}
}

func (a *app) sendAgentPrompt(target agentTarget, message authoring.Message, attach bool) error {
	b := a.sessions
	if err := a.validateMessageCapabilities(message); err != nil {
		return err
	}
	moving := worktreeCreationOperation
	if target.sessionID != "" {
		moving = sessionDeletionOperation.forTarget(target.sessionID)
	}
	for _, slot := range []operationSlot{sessionChangeOperation, moving} {
		if a.operations.Active(slot) {
			return slot.busy()
		}
	}
	current := target.sessionID == b.session.Info.ID
	if current && b.session.missing {
		return errSessionRequiredForPrompt
	}
	place := workbench.BehindWaiting
	if current {
		place = a.runs.nextPlace()
	} else if b.deliveries[target.sessionID] == nil {
		if a.queue.Sending(target.sessionID) {
			return errors.New("open this session first, its last prompt may not have been sent")
		}
		place = workbench.AheadOfWaiting
	}
	to := authoring.Destination{SessionID: target.sessionID}
	if target.sessionID == "" {
		to.Opening = &authoring.SessionOpening{Workspace: target.workspace}
	}
	prompt, err := a.queue.EnqueueIndependent(to, message, a.options, place)
	if err != nil {
		return err
	}
	if current {
		a.runs.callForPrompt(prompt)
		a.runs.syncQueue()
		a.runs.drainQueue()
		if attach {
			b.dismissCatalog()
		}
		return nil
	}
	id := cmp.Or(target.sessionID, string(prompt))
	delivery := b.deliveries[id]
	if delivery == nil {
		delivery = newAgentDelivery(queueProgress{called: prompt})
		b.deliveries[id] = delivery
	}
	if attach {
		delivery.attach = b.pane.dashboard
	}
	if to.Opening != nil {
		b.Tell("dispatching new agent")
		b.startAgentTurn(id, conversation.Session{})
	} else {
		b.checkAgentQueue(id)
	}
	return nil
}

// An instruction left with a Run can become the first prompt even when
// there are no others waiting.
func (b *sessionBrowser) goOnBehind(id string, queue queueProgress) {
	b.deliveries[id] = newAgentDelivery(queue)
	b.checkAgentQueue(id)
}

// An outstanding receipt can outlive the visit that requested it.
func (b *sessionBrowser) resumeDelivery(id string, err error) {
	if err != nil {
		b.pauseDelivery(id, err)
	} else if b.deliveries[id] != nil {
		b.checkAgentQueue(id)
	}
}

func (b *sessionBrowser) advanceAgentQueues(event protocol.CatalogEvent) {
	for id := range b.deliveries {
		if mayReferToSession(event, id) {
			b.checkAgentQueue(id)
		}
	}
}

type agentQueueView struct {
	conversation.View
	steers workbench.SteerSettlement
}

func (b *sessionBrowser) readAgentQueue(ctx context.Context, id string) (agentQueueView, error) {
	view, err := b.runtime.GetSession(ctx, id)
	if err != nil {
		return agentQueueView{}, err
	}
	steers := b.workbench.ResolveSteers(view, nil)
	if len(steers.Missing) != 0 {
		found, err := readSteerDeliveries(ctx, b.runtime, steers.Missing)
		if err != nil {
			return agentQueueView{}, err
		}
		steers = b.workbench.ResolveSteers(view, found)
	}
	return agentQueueView{view, steers}, nil
}

func (b *sessionBrowser) checkAgentQueue(id string) {
	queue := b.workbench.Queue()
	if _, pending := b.workbench.PendingSteer(id); pending || queue.Sending(id) {
		return
	}
	delivery := b.deliveries[id]
	// A change supersedes a pending status read, never an admitted Start.
	b.tasks.application(delivery.slot.superseding(), func(ctx context.Context) (agentQueueView, error) {
		return b.readAgentQueue(ctx, id)
	}, func(snapshot agentQueueView, err error) {
		if err != nil {
			b.pauseDelivery(id, err)
			return
		}
		resume := func() { b.dispatchWaiting(delivery, snapshot.View) }
		if result := snapshot.steers; result.Ready() {
			commit := func() error { return b.finishSteers(id, result) }
			b.recordDelivery(delivery, "save an agent's steering instructions", commit, resume)
			return
		}
		resume()
	})
}

func (b *sessionBrowser) finishSteers(id string, result workbench.SteerSettlement) error {
	draft, combineErr := result.ReturnedDraft()
	if _, occupied := b.workbench.Draft(id); occupied {
		draft = nil
	}
	if err := b.workbench.FinishSteers(result, draft); err != nil {
		return err
	}
	if combineErr != nil {
		warnUncombinedSteers(b, combineErr)
	}
	return nil
}

func (b *sessionBrowser) dispatchWaiting(delivery *agentDelivery, snapshot conversation.View) {
	id := snapshot.Info.ID
	latest, _ := snapshot.LatestRun()
	next, waiting := b.workbench.Queue().View(id).Next()
	switch {
	case snapshot.Info.Activity != protocol.SessionStatusIdle:
		if !latest.Stopping && !b.tasks.operations.Active(agentStopOperation.forTarget(latest.ID)) {
			delivery.queue.called = ""
		}
		b.attachAfterSend(id, delivery)
	case !waiting:
		b.restQueue(id)
	case delivery.queue.due(next, latest):
		b.startAgentTurn(id, snapshot.Session())
	default:
		b.restQueue(id)
		b.showAway(snapshot.Info.SessionCard, true)
	}
}

func (b *sessionBrowser) startAgentTurn(id string, session conversation.Session) {
	queue := b.workbench.Queue()
	prompt, ok := queue.BeginDispatch(id)
	if !ok {
		return
	}
	slot := b.deliveries[id].slot
	if !b.tasks.application(slot, prepareStart(b.runtime, session, prompt),
		func(prepared preparedStart, err error) {
			var start workbench.PendingStart
			if err == nil {
				start, err = queue.StageStart(id, prompt.ID, b.runtime.NewCommand(), prepared.target, prepared.attachments)
			}
			if err != nil {
				b.pauseDelivery(id, errors.Join(err, queue.Requeue(id, prompt.ID)))
				return
			}
			// Runtime owns the ongoing Run even when the dashboard has closed.
			b.tasks.application(slot, func(ctx context.Context) (protocol.RunAdmission, error) {
				return runworkflow.Start(ctx, b.runtime, start)
			}, func(admitted protocol.RunAdmission, err error) {
				b.settleAgentTurn(id, prompt, admitted, err)
			})
		},
	) {
		queue.ReleasePreparation(id)
		b.pauseDelivery(id, slot.busy())
	}
}

func (b *sessionBrowser) recordDelivery(delivery *agentDelivery, action string, commit func() error, resume func()) {
	if err := b.tasks.commitDelivery(delivery.slot, commit, resume); err != nil {
		warnFailed(b, action, err)
	}
}

func (b *sessionBrowser) settleAgentTurn(id string, prompt authoring.Prompt, admitted protocol.RunAdmission, err error) {
	switch {
	case errors.Is(err, mutation.ErrOutcomeUnknown):
		b.pauseDelivery(id, err)
	case err != nil:
		b.requeueAgentPrompt(id, prompt.ID, func() {
			// Another client can start a Run after the status read. Recheck
			// once so its completion cannot fall in the observation gap.
			if prompt.Opening == nil && overtaken(err) {
				b.checkAgentQueue(id)
			} else {
				b.pauseDelivery(id, err)
			}
		})
	default:
		b.recordDelivery(b.deliveries[id], "record an agent's prompt", func() error {
			_, err := b.workbench.Queue().Settle(id, prompt.ID)
			return err
		}, func() { b.agentStarted(id, prompt, admitted) })
	}
}

func (b *sessionBrowser) requeueAgentPrompt(id string, prompt authoring.PromptID, resume func()) {
	b.recordDelivery(b.deliveries[id], "return an agent's prompt to its queue", func() error {
		return b.workbench.Queue().Requeue(id, prompt)
	}, resume)
}

func (b *sessionBrowser) agentStarted(id string, prompt authoring.Prompt, admitted protocol.RunAdmission) {
	if prompt.Opening != nil {
		if b.dashboardOpen() {
			b.pane.showOpening(admitted.SessionID, prompt.Message)
		}
		b.Tell("agent dispatched")
	}
	b.refreshOpenCatalog()
	b.leave(admitted.SessionID)
	delivery := b.deliveries[id]
	if b.workbench.Queue().WaitingCount(id) != 0 {
		delivery.queue = queueProgress{}
		b.checkAgentQueue(id)
	} else {
		delete(b.deliveries, id)
	}
	b.attachAfterSend(admitted.SessionID, delivery)
}

func (b *sessionBrowser) attachAfterSend(id string, delivery *agentDelivery) {
	if delivery.attach != nil && b.dashboardOpen() && delivery.attach == b.pane.dashboard && b.dialog.Foreground() {
		b.dismissCatalog()
		b.switchTo(id)
	}
	delivery.attach = nil
}

// restQueue leaves what waits in a session to the user.
func (b *sessionBrowser) restQueue(id string) {
	delete(b.deliveries, id)
	b.refreshOpenCatalog()
}

func (b *sessionBrowser) pauseDelivery(id string, err error) {
	b.restQueue(id)
	action := "send the reply, open the session to review it"
	if slices.ContainsFunc(b.workbench.Queue().Openings(), func(prompt authoring.Prompt) bool { return string(prompt.ID) == id }) {
		action = "start the agent, ctrl+y to review it"
	}
	warnFailed(b, action, err)
}

// checkAgentTransfer refuses to open a session while its deletion, its answers
// or its next prompt are on their way from here.
func (b *sessionBrowser) checkAgentTransfer(id string) error {
	for _, slot := range []operationSlot{sessionDeletionOperation.forTarget(id), agentReviewOperation.forTarget(id)} {
		if b.tasks.operations.Active(slot) {
			return slot.busy()
		}
	}
	if delivery := b.deliveries[id]; delivery != nil && b.tasks.operations.Active(delivery.slot) && b.workbench.Queue().Sending(id) {
		return delivery.slot.busy()
	}
	return nil
}

func (a *app) stopAgentRun(request protocol.CancelRunRequest) {
	b := a.sessions
	slot := agentStopOperation.forTarget(request.RunID)
	if !b.tasks.application(slot, func(ctx context.Context) (protocol.Cancellation, error) {
		return a.runs.stopRun(ctx, pendingCancellation{request: request})
	}, func(receipt protocol.Cancellation, err error) {
		if err != nil {
			warnFailed(b, "stop the run", err)
		}
		b.refreshOpenCatalog()
	}) {
		b.Warn(slot.busy().Error())
	}
}

// pendingOpenings are the new agents that nothing works on. Their queues are
// named after them.
func (b *sessionBrowser) pendingOpenings() []authoring.Prompt {
	return slices.DeleteFunc(b.workbench.Queue().Openings(), func(prompt authoring.Prompt) bool {
		return b.deliveries[string(prompt.ID)] != nil
	})
}

func (a *app) reviewAgentOpenings() {
	b := a.sessions
	prompts := b.pendingOpenings()
	if len(prompts) == 0 {
		b.Tell("no pending new agents")
		return
	}
	b.openings = control.NewPickerDialog(control.PickerDialogConfig[authoring.Prompt]{
		Stack: b.stack, Title: "Pending new agents", Verb: control.Always[authoring.Prompt]("review"),
		PickerConfig: control.PickerConfig[authoring.Prompt]{
			Placeholder: "search prompts",
			Label:       func(prompt authoring.Prompt) string { return reading.OneLine(promptSummary(prompt.Message)) },
			Detail:      func(prompt authoring.Prompt) string { return workspaceName(prompt.Opening.Workspace) },
			Choose: func(prompt authoring.Prompt) {
				content := prompt.Opening.Workspace + "\n\n" + prompt.Message.Text
				if len(prompt.Message.Attachments) != 0 {
					content += "\n\n" + strings.Join(attachmentLines(prompt.Message), "\n")
				}
				a.confirm.ask("Send the original prompt again?", "Retry", content, func() { b.retryOpening(prompt.ID) })
			},
		},
	})
	b.openings.Show(prompts)
}

func (b *sessionBrowser) retryOpening(prompt authoring.PromptID) {
	if !slices.ContainsFunc(b.pendingOpenings(), func(pending authoring.Prompt) bool { return pending.ID == prompt }) {
		b.Warn("the pending agent has changed, open the list again")
		return
	}
	id := string(prompt)
	delivery := newAgentDelivery(queueProgress{called: prompt})
	b.deliveries[id] = delivery
	start, sent := b.workbench.Queue().PendingStart(id)
	if !sent {
		b.startAgentTurn(id, conversation.Session{})
		return
	}
	b.tasks.application(delivery.slot, retry.UntilReached(func(ctx context.Context) (protocol.RunAdmission, error) {
		return runworkflow.WithdrawStart(ctx, b.runtime, start)
	}), func(admitted protocol.RunAdmission, err error) {
		if err == nil || errors.Is(err, mutation.ErrOutcomeUnknown) {
			b.settleAgentTurn(id, start.Prompt, admitted, err)
			return
		}
		// Nobody has seen it refused, so it is sent once more.
		b.requeueAgentPrompt(id, prompt, func() { b.startAgentTurn(id, conversation.Session{}) })
	})
}
