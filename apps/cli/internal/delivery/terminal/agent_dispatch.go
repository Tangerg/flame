package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Only queues submitted from this terminal are eligible to advance without
// attaching. A saved queue from an earlier visit still needs its usual review.
type agentDelivery struct {
	slot   operationSlot
	attach *agentDashboard
}

func (a *app) sendAgentPrompt(target agentTarget, message authoring.Message, attach bool) error {
	b := a.sessions
	if err := a.validateMessageCapabilities(message); err != nil {
		return err
	}
	if a.operations.Active(sessionChangeOperation) {
		return sessionChangeOperation.busy()
	}
	if a.operations.Active(sessionCenterOperation) {
		return sessionCenterOperation.busy()
	}
	params := authoring.RunStartParameters{SessionID: target.sessionID}
	if target.sessionID == "" {
		params.Opening = &authoring.SessionOpening{DraftID: mutation.NewCommandID(), Workspace: target.workspace}
	}
	params.Options = a.options
	params.CommandID = mutation.NewCommandID()
	id := params.QueueKey()
	current := id == b.session.current.ID
	if current && b.session.freshness == sessionMissing {
		return errSessionRequiredForPrompt
	}
	if !current && b.deliveries[id] == nil {
		if _, found := a.queue.Head(id); found {
			return errors.New("open this session to review its pending input first")
		}
	}
	if err := a.queue.EnqueueIndependent(authoring.RunDraft{
		RunStartParameters: params, Message: message,
	}); err != nil {
		return err
	}
	if current {
		a.runs.syncQueue()
		if a.runs.drainQueue() {
			b.catalogNotice("starting reply")
		} else {
			b.catalogNotice("reply queued")
		}
		if attach {
			b.dismissCatalog()
		}
		return nil
	}
	delivery := b.deliveries[id]
	if delivery == nil {
		delivery = &agentDelivery{slot: exclusiveSlot("agent dispatch")}
		b.deliveries[id] = delivery
	}
	if attach {
		delivery.attach = b.pane.dashboard
	}
	if params.Opening != nil {
		b.catalogNotice("dispatching new agent")
		b.startAgentTurn(id)
	} else {
		b.catalogNotice("reply queued")
		b.checkAgentQueue(id)
	}
	return nil
}

func (b *sessionBrowser) advanceAgentQueues(event protocol.CatalogEvent) {
	for id := range b.deliveries {
		if mayReferToSession(event, id) {
			b.checkAgentQueue(id)
		}
	}
}

func (b *sessionBrowser) checkAgentQueue(id string) {
	queue := b.workbench.Queue()
	if _, busy := queue.Dispatching(id); busy {
		return
	}
	delivery := b.deliveries[id]
	// A change supersedes a pending status read, never an admitted Start.
	b.tasks.application(delivery.slot.superseding(), func(ctx context.Context) (conversation.SessionSnapshot, error) {
		return b.runtime.GetSession(ctx, id)
	}, func(snapshot conversation.SessionSnapshot, err error) {
		if err != nil {
			b.pauseDelivery(id, err)
			return
		}
		if snapshot.Session.Status == protocol.SessionStatusIdle {
			b.startAgentTurn(id)
			return
		}
		b.attachAfterSend(id, delivery)
	})
}

func (b *sessionBrowser) startAgentTurn(id string) {
	queue := b.workbench.Queue()
	head, ok := queue.BeginDispatch(id)
	if !ok {
		return
	}
	slot := b.deliveries[id].slot
	if !b.tasks.application(slot, prepareStart(b.runtime, b.workbench, head.Command),
		func(prepared preparedStart, err error) {
			if err == nil {
				head, err = b.stageAgentTurn(head.Command, prepared)
			}
			if err != nil {
				queue.ReleasePreparation(id)
				b.pauseDelivery(id, err)
				return
			}
			b.deliverAgentTurn(head)
		},
	) {
		queue.ReleasePreparation(id)
		b.pauseDelivery(id, slot.busy())
	}
}

func (b *sessionBrowser) stageAgentTurn(command authoring.RunDraft, prepared preparedStart) (workbench.PendingRun, error) {
	guard, err := b.replayPolicy.NewGuard()
	if err != nil {
		return workbench.PendingRun{}, err
	}
	return b.workbench.Queue().PrepareDispatch(command.QueueKey(), command.CommandID, prepared.target, guard, prepared.attachments)
}

func (b *sessionBrowser) deliverAgentTurn(pending workbench.PendingRun) {
	command := pending.Command
	id := command.QueueKey()
	delivery := b.deliveries[id]
	// Runtime owns the ongoing Run even when the dashboard has closed.
	b.tasks.application(delivery.slot, func(ctx context.Context) (runworkflow.Opening, error) {
		if !b.replayPolicy.Replayable(pending.Dispatch.Replay) {
			return runworkflow.RecoverPendingStart(ctx, b.runtime, pending, b.replayPolicy)
		}
		return runworkflow.OpenPendingStart(ctx, b.runtime, b.workbench, pending, b.replayPolicy)
	}, func(opened runworkflow.Opening, err error) {
		queue := b.workbench.Queue()
		if err == nil || errors.Is(err, conversation.ErrOpeningRetired) {
			_, settleErr := queue.SettleDispatch(id, command.CommandID)
			err = errors.Join(err, settleErr)
		} else if !mutation.OutcomeUnknown(err) {
			requeueErr := queue.RequeueDispatch(id, command.CommandID)
			// Another client can start a Run after the status read. Recheck
			// once so its completion cannot fall in the observation gap.
			if requeueErr == nil && command.Opening == nil && (errors.Is(err, conversation.ErrSessionBusy) || errors.Is(err, protocol.ErrConditionStale)) {
				b.checkAgentQueue(id)
				return
			}
			err = errors.Join(err, requeueErr)
		}
		if err != nil {
			b.pauseDelivery(id, err)
			return
		}
		label := "reply sent"
		if command.Opening != nil {
			label = "agent dispatched"
			if b.dashboardOpen() {
				b.pane.showOpening(opened.SessionID, command.Message)
			}
		}
		b.catalogNotice(label)
		b.refreshOpenCatalog()
		b.leave(opened.SessionID)
		if _, more := queue.Head(id); more {
			b.checkAgentQueue(id)
		} else {
			delete(b.deliveries, id)
		}
		b.attachAfterSend(opened.SessionID, delivery)
	})
}

func (b *sessionBrowser) attachAfterSend(id string, delivery *agentDelivery) {
	if delivery.attach != nil && b.dashboardOpen() && delivery.attach == b.pane.dashboard && b.dialog.Foreground() {
		b.dismissCatalog()
		b.switchTo(id)
	}
	delivery.attach = nil
}

func (b *sessionBrowser) pauseDelivery(id string, err error) {
	delete(b.deliveries, id)
	notice := "could not send the reply, open the session to review: %v"
	if head, found := b.workbench.Queue().Head(id); found && head.Command.Opening != nil {
		notice = "could not start the agent, ctrl+y to review: %v"
	}
	b.catalogNotice(fmt.Sprintf(notice, err))
}

func (b *sessionBrowser) checkAgentTransfer(id string) error {
	if delivery := b.deliveries[id]; delivery != nil {
		if _, busy := b.workbench.Queue().Dispatching(id); busy {
			return delivery.slot.busy()
		}
	}
	return nil
}

func (a *app) stopAgentRun(session conversation.Session, runID, reason string) {
	b := a.sessions
	request := conversation.CancelRun{SessionKey: session.Key(), RunID: runID, Reason: reason}
	if !b.tasks.application(sessionCenterOperation, func(ctx context.Context) (protocol.Cancellation, error) {
		return a.runs.submitCancellation(ctx, pendingCancellation{request: request})
	}, func(receipt protocol.Cancellation, err error) {
		status, _, err := cancellationStatus(receipt, err)
		if err != nil {
			b.catalogNotice("could not stop run · " + err.Error())
		} else {
			b.catalogNotice(status)
		}
		b.refreshOpenCatalog()
	}) {
		b.catalogNotice(sessionCenterOperation.busy().Error())
	}
}

func (b *sessionBrowser) pendingOpenings() []workbench.PendingRun {
	return slices.DeleteFunc(b.workbench.Queue().PendingOpenings(), func(head workbench.PendingRun) bool {
		id := head.Command.QueueKey()
		return id == b.session.current.ID || b.deliveries[id] != nil
	})
}

func (a *app) reviewAgentOpenings() {
	b := a.sessions
	items := b.pendingOpenings()
	if len(items) == 0 {
		b.catalogNotice("no pending new agents")
		return
	}
	slices.SortFunc(items, func(left, right workbench.PendingRun) int {
		return strings.Compare(left.Command.QueueKey(), right.Command.QueueKey())
	})
	b.openings = newPickerDialog(pickerDialogConfig[workbench.PendingRun]{
		stack: b.stack, title: "Pending new agents", verb: always[workbench.PendingRun]("review"),
		pickerConfig: pickerConfig[workbench.PendingRun]{
			placeholder: "search prompts",
			label:       func(head workbench.PendingRun) string { return statusLineText(promptSummary(head.Command.Message)) },
			detail:      func(head workbench.PendingRun) string { return workspaceName(head.Command.Opening.Workspace) },
			choose: func(head workbench.PendingRun) {
				command := head.Command
				id := command.QueueKey()
				content := command.Opening.Workspace + "\n\n" + command.Message.Text
				if len(command.Message.Attachments) != 0 {
					content += "\n\n" + strings.Join(attachmentLines(command.Message), "\n")
				}
				a.confirm.ask("Send the original prompt again?", "Retry", content, func() {
					current, ok := a.queue.Head(id)
					if !ok || current.Command.CommandID != command.CommandID || b.deliveries[id] != nil {
						b.catalogNotice("pending agent changed")
						return
					}
					b.deliveries[id] = &agentDelivery{slot: exclusiveSlot("agent dispatch")}
					if current.Dispatch != nil {
						b.deliverAgentTurn(current)
					} else {
						b.startAgentTurn(id)
					}
				})
			},
		},
	})
	b.openings.show(items)
}
