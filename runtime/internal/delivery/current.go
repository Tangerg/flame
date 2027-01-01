package delivery

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type actionKey [32]byte

// condition binds a decision to its principal and the facts that can invalidate it.
// Counters, progress and read-window positions never enter it.
func (k actionKey) condition(ctx context.Context, method Name, parts ...string) string {
	mac := hmac.New(sha256.New, k[:])
	mac.Write([]byte("action\x00"))
	for _, part := range append([]string{operation.ScopedKey(ctx, string(method))}, parts...) {
		mac.Write(binary.BigEndian.AppendUint64(nil, uint64(len(part))))
		mac.Write([]byte(part))
	}
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (k actionKey) allow(ctx context.Context, method Name, parts ...string) protocol.Action {
	return protocol.Action{Condition: k.condition(ctx, method, parts...)}
}

func (k actionKey) respondAction(ctx context.Context, root sessions.RunState) protocol.Action {
	return k.allow(ctx, RunsRespond, root.SessionID().String(), root.HistoryID, root.ID().String(), root.RequestVersion)
}

func (k actionKey) steerAction(ctx context.Context, session protocol.SessionKey, rootID, segment string) protocol.Action {
	return k.allow(ctx, RunsSteer, session.SessionID, session.HistoryID, rootID, segment)
}

func (k actionKey) cancelAction(ctx context.Context, session protocol.SessionKey, id string, child bool) protocol.Action {
	return k.allow(ctx, RunsCancel, session.SessionID, session.HistoryID, id, strconv.FormatBool(child))
}

func matchesCondition(action protocol.Action, condition string) bool {
	return action.Allowed() && hmac.Equal([]byte(action.Condition), []byte(condition))
}

func unavailableAction(reason error) protocol.Action {
	return protocol.Action{Reason: toFailure(reason).Problem().Code}
}

func (h *handler) startAction(ctx context.Context, entry sessions.Info) (protocol.Action, runs.OpeningBasis, error) {
	basis, err := entry.OpeningBasis()
	if err != nil {
		err = wireRunStartError(err)
		return unavailableAction(err), basis, err
	}
	if basis.Isolated && !h.IsolationAvailable {
		return unavailableAction(protocol.ErrIsolationUnavailable), basis, protocol.ErrIsolationUnavailable
	}
	return h.actions.allow(ctx, RunsStart, basis.SessionID.String(), basis.HistoryID, basis.LatestRoot.String(), basis.WorkspaceID, basis.Project.String(), strconv.FormatUint(basis.ProjectRevision, 10), strconv.FormatBool(basis.Isolated), basis.DefaultsVersion), basis, nil
}

func (h *handler) presentInfo(ctx context.Context, entry sessions.Info, control func(runs.ActiveRoot) runs.ControlState) (*protocol.SessionInfo, error) {
	card := presentCard(entry.Card(control))
	start, _, _ := h.startAction(ctx, entry)
	current := protocol.Current{Start: start, Policy: *presentEffectiveMode(h.Approvals.Resolve(entry.Policy), card.ID), Unresolved: presentEffects(entry.Unresolved)}
	if entry.Goal != nil {
		goal, err := presentGoal(*entry.Goal, entry.HistoryID)
		if err != nil {
			return nil, err
		}
		current.Goal = goal
	}
	if state, authored := entry.Plan.Authored(); authored {
		current.Plan = presentPlan(card.ID, state.Snapshot())
	}
	if entry.Maintenance != nil {
		current.Maintenance = new(presentMaintenance(*entry.Maintenance))
	}
	return &protocol.SessionInfo{AnnotationCount: strconv.FormatInt(entry.AnnotationCount, 10), SessionCard: card, Current: current}, nil
}

func presentTrigger(source project.BackgroundSource) protocol.TriggerRef {
	return protocol.TriggerRef{
		Source:    protocol.Source{InstallationID: source.InstallationID, Release: source.Release, ContributionID: source.Contribution, Contract: source.Contract, ContractDigest: source.ContractDigest},
		ProjectID: source.ProjectID.String(), Event: source.Name, OccurrenceID: source.ID, OccurrenceVersion: source.Version,
	}
}

func presentSessionModel(model flamemodel.Selection) protocol.SessionModel {
	return protocol.SessionModel{Provider: model.Provider(), Model: model.Model(), ReasoningEffort: model.ReasoningEffort()}
}

type runControls map[identity.RunID]runs.ControlState

func (controls runControls) root(active runs.ActiveRoot) runs.ControlState {
	return controls[active.ID]
}

func (h *handler) runControls(records []sessions.RunRecord) runControls {
	var active []*run.Run
	for i := range records {
		value := &records[i].Run
		if !value.State().IsTerminal() {
			active = append(active, value)
		}
	}
	return h.RunStreams.ObserveControls(active)
}

func (h *handler) presentRuns(ctx context.Context, records []sessions.RunRecord, controls runControls) []protocol.Run {
	out := make([]protocol.Run, len(records))
	for i, record := range records {
		out[i] = h.presentRun(ctx, record, controls[record.ID()])
	}
	return out
}

func (h *handler) presentRun(ctx context.Context, record sessions.RunRecord, control runs.ControlState) protocol.Run {
	value := record.Run
	lineage := value.Lineage()
	out := protocol.Run{
		Ordinal: strconv.FormatInt(record.Ordinal, 10),
		ID:      value.ID().String(), SessionID: value.SessionID().String(), HistoryID: record.HistoryID, RootRunID: value.RootID().String(),
		ParentRunID: lineage.ParentRunID().String(), SpawnedByItemID: lineage.SpawnedByItemID().String(), TaskLabel: record.TaskLabel,
		OpeningItemID: record.OpeningItemID.String(), OpeningKeyDigest: record.OpeningKeyDigest,
		GoalID: value.GoalIncarnationID().String(), Compaction: presentCompaction(value.Compaction()),
		Status: presentRunStatus(value.State()), Stopping: control.Stopping, Recovering: control.Recovering,
		CreatedAt: value.CreatedAt(), FinishedAt: value.FinishedAt(),
		Model: presentSessionModel(value.ModelSelection()), Usage: presentUsage(record.Usage.Summary),
		ActiveMS: strconv.FormatInt(value.ActiveDuration().Milliseconds(), 10),
	}
	if tokens := record.Usage.ContextTokens; tokens > 0 {
		out.ContextTokens = strconv.FormatInt(tokens, 10)
	}
	if record.Background != nil {
		out.Background = new(presentTrigger(*record.Background))
	}
	if value.State().IsTerminal() {
		out.Outcome = new(presentOutcome(value))
	}
	out.Actions = h.runActions(ctx, record.RunState, control)
	return out
}

func (h *handler) runActions(ctx context.Context, record sessions.RunState, control runs.ControlState) protocol.RunActions {
	blocked := func(reason error) protocol.RunActions {
		denied := unavailableAction(reason)
		return protocol.RunActions{Steer: denied, Respond: denied, Cancel: denied}
	}
	switch {
	case record.State().IsTerminal():
		return blocked(protocol.ErrRunFinished)
	case control.Stopping:
		return blocked(protocol.ErrRunStopping)
	}
	key := protocol.SessionKey{SessionID: record.SessionID().String(), HistoryID: record.HistoryID}
	actions := protocol.RunActions{Cancel: h.actions.cancelAction(ctx, key, record.ID().String(), record.Lineage().IsChild())}
	if control.Recovering {
		actions.Steer = unavailableAction(protocol.ErrSessionBusy)
		actions.Respond = unavailableAction(protocol.ErrSessionBusy)
		return actions
	}
	if record.Lineage().IsChild() {
		actions.Steer = unavailableAction(protocol.ErrInvalidParams)
		actions.Respond = unavailableAction(protocol.ErrInvalidParams)
		return actions
	}
	if record.State() == run.Waiting {
		actions.Steer = unavailableAction(protocol.ErrRunWaiting)
		if !record.Capabilities().MissingFrom(h.runCapabilities()).IsEmpty() {
			actions.Respond = unavailableAction(protocol.ErrCapabilityUnavailable)
		} else if record.RequiredCount == 0 || record.RequestVersion == "" {
			actions.Respond = unavailableAction(protocol.ErrNotResumable)
		} else {
			actions.Respond = h.actions.respondAction(ctx, record)
		}
		return actions
	}
	if record.Compaction() != nil {
		actions.Steer = unavailableAction(protocol.ErrSessionBusy)
	} else {
		actions.Steer = h.actions.steerAction(ctx, key, record.ID().String(), record.ActiveSegmentID().String())
	}
	actions.Respond = unavailableAction(protocol.ErrRequestClosed)
	return actions
}

func ownerActor() protocol.Actor { return protocol.Actor{Kind: protocol.ActorOwner, ID: "local"} }
