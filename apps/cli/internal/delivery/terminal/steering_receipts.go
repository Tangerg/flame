package terminal

import (
	"context"
	"fmt"
	"slices"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type steerReceiptStatus string

const (
	steerPending     steerReceiptStatus = ""
	steerAccepted    steerReceiptStatus = "accepted"
	steerVerifying   steerReceiptStatus = "verifying"
	steerApplied     steerReceiptStatus = "applied"
	steerNotApplied  steerReceiptStatus = "not-applied"
	steerUnconfirmed steerReceiptStatus = "unconfirmed"
)

type steerReceipt struct {
	key         protocol.SessionKey
	commandID   authoring.CommandID
	runID       string
	userItemID  string
	delivery    protocol.Delivery
	verify      bool
	readFailure error
	presented   steerReceiptStatus
}

func (s *steerReceipt) status() steerReceiptStatus {
	if s.userItemID == "" {
		if s.verify {
			return steerUnconfirmed
		}
		return steerPending
	}
	switch s.delivery.Disposition {
	case protocol.InputApplied:
		return steerApplied
	case protocol.InputNotApplied:
		return steerNotApplied
	}
	if s.readFailure != nil {
		return steerUnconfirmed
	}
	if s.verify {
		return steerVerifying
	}
	return steerAccepted
}

type steerReceipts struct {
	entries []*steerReceipt
}

func (s *steerReceipts) track(pending workbench.PendingSteer) *steerReceipt {
	for _, entry := range s.entries {
		if entry.key.SessionID == pending.SessionID() && entry.commandID == pending.CommandID() {
			return entry
		}
	}
	target := pending.Target()
	entry := &steerReceipt{
		key: protocol.SessionKey{SessionID: pending.SessionID(), HistoryID: target.HistoryID}, commandID: pending.CommandID(),
		runID: target.RunID,
	}
	s.entries = append(s.entries, entry)
	return entry
}

func (s *steerReceipts) confirm(result runworkflow.SteerResult) {
	if result.Retired() {
		s.remove(result.Pending)
		return
	}
	s.track(result.Pending).userItemID = result.UserItemID()
}

func (s *steerReceipts) remove(pending workbench.PendingSteer) {
	s.entries = slices.DeleteFunc(s.entries, func(entry *steerReceipt) bool {
		return entry.key.SessionID == pending.SessionID() && entry.commandID == pending.CommandID()
	})
}

func (s *steerReceipts) observeSnapshot(snapshot conversation.SessionSnapshot) {
	for _, entry := range s.entries {
		if entry.key != snapshot.Session.Key() {
			continue
		}
		for _, delivery := range snapshot.Deliveries {
			if delivery.RootRunID == entry.runID && delivery.UserItemID == entry.userItemID && delivery.Origin == protocol.DeliverySteer {
				entry.delivery = delivery
			}
		}
		if run, found := snapshot.RunByID(entry.runID); found {
			entry.verify = run.Status == protocol.RunStatusFinished
		} else if entry.userItemID != "" {
			// The run may lie outside this window. Resolve the receipt by its own key.
			entry.verify = true
		}
	}
}

func (s *steerDesk) restoreSteerReceipts(snapshot conversation.SessionSnapshot) {
	if pending, exists := s.workbench.PendingSteer(snapshot.Session.ID); exists {
		s.receipts.track(pending)
	}
	s.receipts.observeSnapshot(snapshot)
	s.refreshSteerPresentation()
	s.readSteerReceipts()
}

func (s *steerDesk) refreshSteerPresentation() {
	for _, entry := range s.receipts.entries {
		if entry.key == s.session.current.Key() && entry.runID == s.runs.conversation().RunID() {
			entry.presented = steerPending
		}
	}
	s.presentSteerReceipts()
}

func (s *steerDesk) readSteerReceipts() {
	if s.tasks.operations.Active(steerReceiptReadOperation) {
		return
	}
	for _, entry := range s.receipts.entries {
		if entry.key != s.session.current.Key() || entry.status() != steerVerifying {
			continue
		}
		req := protocol.GetInputRequest{SessionKey: entry.key, UserItemID: entry.userItemID}
		s.tasks.session(steerReceiptReadOperation, func(ctx context.Context) (protocol.Delivery, error) {
			return s.runtime.ReadInputDelivery(ctx, req)
		}, func(delivery protocol.Delivery, err error) {
			if err == nil && (delivery.RootRunID != entry.runID || delivery.Origin != protocol.DeliverySteer || delivery.Disposition == protocol.InputPending) {
				err = fmt.Errorf("missing settled steer delivery for run %s", entry.runID)
			}
			if err == nil {
				entry.delivery = delivery
			}
			entry.readFailure = err
			s.presentSteerReceipts()
			s.readSteerReceipts()
		})
		return
	}
}

func (s *steerDesk) presentSteerReceipts() {
	selected := s.receiptToPresent()
	if selected == nil {
		return
	}
	identity := selected.userItemID
	if identity == "" {
		identity = string(selected.commandID)
	}
	status := selected.status()
	label := steerReceiptLabel(status)
	if selected.delivery.Reason != "" {
		label += format.Separator + selected.delivery.Reason
	}
	if selected.delivery.Observation == protocol.ObservationUnknown {
		label += format.Separator + "model observation unknown"
	}
	if selected.runID != s.runs.conversation().RunID() {
		label += format.Separator + shortIdentity(selected.runID)
	}
	label += format.Separator + identity
	if selected.readFailure != nil && status == steerUnconfirmed {
		label += ": " + selected.readFailure.Error()
	}
	s.notify(label)
}

func (s *steerDesk) receiptToPresent() *steerReceipt {
	var selected *steerReceipt
	for _, entry := range s.receipts.entries {
		if entry.key != s.session.current.Key() {
			continue
		}
		status := entry.status()
		if status == steerPending || entry.presented == status {
			continue
		}
		entry.presented = status
		if selected == nil || steerReceiptPriority(status) >= steerReceiptPriority(selected.status()) {
			selected = entry
		}
	}
	if selected == nil {
		return nil
	}
	runID := selected.runID
	for _, entry := range s.receipts.entries {
		if entry.key == s.session.current.Key() && entry.runID == runID &&
			steerReceiptPriority(entry.status()) >= steerReceiptPriority(selected.status()) {
			selected = entry
		}
	}
	return selected
}

func steerReceiptLabel(status steerReceiptStatus) string {
	switch status {
	case steerAccepted:
		return "steer accepted · waiting to enter execution context"
	case steerVerifying:
		return "steer accepted · verifying application"
	case steerApplied:
		return "steer applied to execution context"
	case steerNotApplied:
		return "steer not applied to this run"
	case steerUnconfirmed:
		return "steer application remains unconfirmed after this run"
	default:
		return ""
	}
}

// A later group outranks an earlier one when several receipts describe one steer.
var steerReceiptPrecedence = [][]steerReceiptStatus{
	{steerApplied},
	{steerAccepted, steerVerifying},
	{steerNotApplied, steerUnconfirmed},
}

func steerReceiptPriority(status steerReceiptStatus) int {
	return slices.IndexFunc(steerReceiptPrecedence, func(group []steerReceiptStatus) bool { return slices.Contains(group, status) }) + 1
}
