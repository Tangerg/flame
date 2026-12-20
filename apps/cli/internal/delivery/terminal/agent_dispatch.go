package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// Only queues submitted from this terminal are eligible to advance without
// attaching. A saved queue from an earlier visit still needs its usual review.
type agentDelivery struct {
	slot      operationSlot
	attach    *agentDashboard
	conflicts int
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
		opening, err := authoring.NewSessionStart(target.workspace)
		if err != nil {
			return err
		}
		params = opening
	}
	params.Options = a.options
	params.CommandID = mutation.NewCommandID()
	id := params.SessionID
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
		b.pane.dashboard.showOpening(id, message)
		b.catalogNotice("dispatching new agent")
		b.startAgentTurn(id)
	} else {
		b.catalogNotice("reply queued · " + shortIdentity(id))
		b.checkAgentQueue(id)
	}
	return nil
}

func (b *sessionBrowser) advanceAgentQueues(event changefeed.Event) {
	for id := range b.deliveries {
		if event.Type == protocol.RuntimeResync || len(event.SessionIDs) == 0 || slices.Contains(event.SessionIDs, id) {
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
	conflicts := delivery.conflicts
	// A change supersedes a pending status read, never an admitted Start.
	b.tasks.application(delivery.slot.superseding(), func(ctx context.Context) (conversation.SessionSnapshot, error) {
		if conflicts > 0 {
			if err := runtimeRecoveryBackoff.Wait(ctx, conflicts); err != nil {
				return conversation.SessionSnapshot{}, err
			}
		}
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
		delivery.conflicts = 0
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
	if !b.tasks.application(slot, preparePromptInput(b.runtime, b.workbench, head.Command.Message),
		func(prepared *workbench.PreparedAttachments, err error) {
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

func (b *sessionBrowser) stageAgentTurn(command authoring.RunDraft, prepared *workbench.PreparedAttachments) (workbench.PendingRun, error) {
	guard, err := b.replayPolicy.NewGuard()
	if err != nil {
		return workbench.PendingRun{}, err
	}
	return b.workbench.Queue().PrepareDispatch(command.SessionID, command.CommandID, guard, prepared)
}

func (b *sessionBrowser) deliverAgentTurn(pending workbench.PendingRun) {
	command := pending.Command
	id := command.SessionID
	delivery := b.deliveries[id]
	// The application lease releases the opening stream at acknowledgement.
	// Runtime owns the ongoing Run even when the dashboard has closed.
	b.tasks.application(delivery.slot, func(ctx context.Context) (runworkflow.Opening, error) {
		if !b.replayPolicy.Replayable(pending.Dispatch.Replay) {
			return runworkflow.RecoverPendingStart(ctx, b.runtime, pending, b.replayPolicy)
		}
		return runworkflow.OpenPendingStart(ctx, b.runtime, b.workbench, pending, b.replayPolicy)
	}, func(_ runworkflow.Opening, err error) {
		queue := b.workbench.Queue()
		if err == nil || errors.Is(err, conversation.ErrOpeningRetired) {
			_, settleErr := queue.SettleDispatch(id, command.CommandID)
			err = errors.Join(err, settleErr)
		} else if !mutation.OutcomeUnknown(err) {
			requeueErr := queue.RequeueDispatch(id, command.CommandID)
			// Runtime can publish the idle snapshot before releasing admission.
			// Only a definitive refusal lets the FIFO head try again after refetch.
			if requeueErr == nil && command.Opening == nil &&
				(errors.Is(err, conversation.ErrSessionBusy) || errors.Is(err, conversation.ErrSessionHasActiveRun)) {
				delivery.conflicts++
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
		}
		b.catalogNotice(label + " · " + shortIdentity(id))
		delivery.conflicts = 0
		b.refreshOpenCatalog()
		if _, more := queue.Head(id); more {
			b.checkAgentQueue(id)
		} else {
			delete(b.deliveries, id)
		}
		b.attachAfterSend(id, delivery)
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
	action := "open session to review"
	if head, found := b.workbench.Queue().Head(id); found && head.Command.Opening != nil {
		action = "ctrl+y to review"
	}
	b.catalogNotice(fmt.Sprintf("%s · %s · %v", shortIdentity(id), action, err))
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
	guard, err := b.replayPolicy.NewGuard()
	if err != nil {
		b.catalogNotice(err.Error())
		return
	}
	request := conversation.CancelRun{SessionKey: session.Key(), CommandID: mutation.NewCommandID(), RunID: runID, Reason: reason}
	if !b.tasks.application(sessionCenterOperation, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, a.runs.submitCancellation(ctx, request, guard)
	}, func(_ struct{}, err error) {
		switch {
		case errors.Is(err, conversation.ErrRunFinished):
			b.catalogNotice("run already finished")
		case err != nil:
			b.catalogNotice("could not stop run · " + err.Error())
		default:
			b.catalogNotice("stop acknowledged · " + shortIdentity(runID))
		}
		b.refreshOpenCatalog()
	}) {
		b.catalogNotice(sessionCenterOperation.busy().Error())
	}
}

func (b *sessionBrowser) pendingOpenings() []workbench.PendingRun {
	return slices.DeleteFunc(b.workbench.Queue().PendingOpenings(), func(head workbench.PendingRun) bool {
		id := head.Command.SessionID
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
		return strings.Compare(left.Command.SessionID, right.Command.SessionID)
	})
	b.openings = newPickerDialog(pickerDialogConfig[workbench.PendingRun]{
		stack: b.stack, theme: b.theme, glyphs: b.glyphs, title: "Pending new agents", search: "search prompts",
		where: layout.Placement{Width: wideDialogWidth, Height: tallDialogHeight},
		label: func(head workbench.PendingRun) string {
			return shortIdentity(head.Command.SessionID) + " · " + statusLineText(promptSummary(head.Command.Message))
		},
		detail: func(head workbench.PendingRun) string { return head.Command.Opening.Workspace },
		choose: func(head workbench.PendingRun) {
			command := head.Command
			id := command.SessionID
			content := command.Opening.Workspace + "\n\n" + command.Message.Text
			if len(command.Message.Attachments) != 0 {
				content += "\n\n" + strings.Join(attachmentLines(command.Message), "\n")
			}
			a.confirm.ask("Pending agent", "Retry the original prompt?", "Retry", content, func() {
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
	})
	b.openings.show(items)
}
