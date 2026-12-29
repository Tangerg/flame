package sessions

import (
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

type parkedRunTerminalization struct {
	sessionID            identity.SessionID
	finishedAt           time.Time
	ending               run.Ending
	pending              runs.Pending
	snapshot             Snapshot
	conversationMessages []chat.Message
}

func (p parkedRunTerminalization) build() (TerminalPlan, error) {
	runsByID, err := p.indexRuns()
	if err != nil {
		return TerminalPlan{}, err
	}
	conversationMessages := p.conversationMessages
	terminalRuns, err := p.terminalRuns(runsByID, len(p.snapshot.Messages)+len(conversationMessages))
	if err != nil {
		return TerminalPlan{}, err
	}
	items, err := p.terminalItems()
	if err != nil {
		return TerminalPlan{}, err
	}
	root := p.pending.Root()
	plan, err := newTerminalPlan(terminalRuns, items, conversationMessages, root.MemberID)
	if err != nil {
		return TerminalPlan{}, err
	}
	rootRun, _ := plan.RootRun()
	if rootRun.ID() != p.pending.Root().RunID {
		return TerminalPlan{}, fmt.Errorf(
			"sessions: terminalize parked run tree %q: root admission differs from pending",
			p.pending.Root().RunID,
		)
	}
	return plan, nil
}

func (p parkedRunTerminalization) indexRuns() (map[identity.RunID]run.Run, error) {
	runsByID := make(map[identity.RunID]run.Run, len(p.snapshot.Runs))
	for _, r := range p.snapshot.Runs {
		if _, duplicate := runsByID[r.ID()]; duplicate {
			return nil, fmt.Errorf(
				"sessions: terminalize parked run tree %q: duplicate run %q",
				p.pending.Root().RunID,
				r.ID(),
			)
		}
		runsByID[r.ID()] = r.Run
	}
	root, found := runsByID[p.pending.Root().RunID]
	if !found || !root.Lineage().IsRoot() {
		return nil, fmt.Errorf(
			"sessions: terminalize parked run tree %q: root run is missing",
			p.pending.Root().RunID,
		)
	}
	pendingRunIDs := make(map[identity.RunID]struct{}, len(p.pending.Continuations))
	for _, continuation := range p.pending.Continuations {
		pendingRunIDs[continuation.RunID] = struct{}{}
	}
	for _, r := range p.snapshot.Runs {
		if r.Lineage().TreeRootID(r.ID()) != p.pending.Root().RunID || r.State().IsTerminal() {
			continue
		}
		if _, covered := pendingRunIDs[r.ID()]; !covered {
			return nil, fmt.Errorf(
				"sessions: terminalize parked run tree %q: non-terminal run %q has no pending continuation",
				p.pending.Root().RunID,
				r.ID(),
			)
		}
	}
	return runsByID, nil
}

func (p parkedRunTerminalization) terminalRuns(
	runsByID map[identity.RunID]run.Run,
	messageMark int,
) ([]run.Replacement, error) {
	terminalRuns := make([]run.Replacement, 0, len(p.pending.Continuations))
	for _, continuation := range p.pending.Continuations {
		parked, found := runsByID[continuation.RunID]
		if !found {
			return nil, fmt.Errorf(
				"sessions: terminalize parked run tree %q: run %q is missing",
				p.pending.Root().RunID,
				continuation.RunID,
			)
		}
		if parked.SessionID() != p.sessionID || parked.State() != run.Waiting {
			return nil, fmt.Errorf(
				"sessions: terminalize parked run tree %q: run %q differs from its continuation",
				p.pending.Root().RunID,
				parked.ID(),
			)
		}
		replacement, err := parked.Replace().Terminate(run.Termination{
			Ending: p.ending, FinishedAt: p.finishedAt, MessageMark: parked.Lineage().MessageMark(messageMark),
		})
		if err != nil {
			return nil, fmt.Errorf("sessions: terminalize parked run %q: %w", parked.ID(), err)
		}
		terminalRuns = append(terminalRuns, replacement)
	}
	return terminalRuns, nil
}

func (p parkedRunTerminalization) terminalItems() ([]transcript.Replacement, error) {
	projection := newParkedTerminalItemProjection(p)
	for _, item := range p.snapshot.Items {
		if err := projection.project(item); err != nil {
			return nil, err
		}
	}
	if err := projection.validateComplete(); err != nil {
		return nil, err
	}
	return projection.items, nil
}

type parkedInterrupt struct {
	open  runs.OpenInterrupt
	runID identity.RunID
}

type parkedTerminalItemProjection struct {
	owner         parkedRunTerminalization
	interrupts    map[identity.ItemID]parkedInterrupt
	pendingRunIDs map[identity.RunID]struct{}
	drained       map[identity.ItemID]runs.DrainedTool
	items         []transcript.Replacement
}

func newParkedTerminalItemProjection(owner parkedRunTerminalization) *parkedTerminalItemProjection {
	runByMember := make(map[string]identity.RunID, len(owner.pending.Continuations))
	for _, continuation := range owner.pending.Continuations {
		runByMember[continuation.MemberID] = continuation.RunID
	}
	interrupts := make(map[identity.ItemID]parkedInterrupt, len(owner.pending.Interrupts))
	for _, interruption := range owner.pending.Interrupts {
		interrupts[interruption.ItemID] = parkedInterrupt{
			open: interruption, runID: runByMember[interruption.MemberID],
		}
	}
	pendingRunIDs := make(map[identity.RunID]struct{}, len(owner.pending.Continuations))
	drained := make(map[identity.ItemID]runs.DrainedTool)
	for _, continuation := range owner.pending.Continuations {
		pendingRunIDs[continuation.RunID] = struct{}{}
		for _, drainedTool := range continuation.DrainedTools {
			drained[drainedTool.ItemID] = drainedTool
		}
	}
	return &parkedTerminalItemProjection{
		owner:         owner,
		interrupts:    interrupts,
		pendingRunIDs: pendingRunIDs,
		drained:       drained,
		items:         make([]transcript.Replacement, 0, len(interrupts)+len(drained)),
	}
}

func (p *parkedTerminalItemProjection) project(item transcript.Item) error {
	if request, found := p.interrupts[item.ID()]; found {
		return p.projectInterrupt(item, request)
	}
	if _, found := p.drained[item.ID()]; found {
		return p.projectDrained(item)
	}
	if _, pending := p.pendingRunIDs[item.RunID()]; pending && item.Status() == transcript.ItemRunning {
		return fmt.Errorf(
			"sessions: terminalize parked run tree %q: running item %q has no matching interrupt",
			p.owner.pending.Root().RunID,
			item.ID(),
		)
	}
	return nil
}

func (p *parkedTerminalItemProjection) projectDrained(item transcript.Item) error {
	settled, err := p.owner.terminalDrainedItem(item)
	if err != nil {
		return err
	}
	p.items = append(p.items, settled)
	delete(p.drained, item.ID())
	return nil
}

func (p *parkedTerminalItemProjection) projectInterrupt(
	item transcript.Item,
	request parkedInterrupt,
) error {
	owner := p.owner
	if item.SessionID() != owner.sessionID || item.RunID() != request.runID {
		return fmt.Errorf(
			"sessions: terminalize parked run tree %q: interrupt item %q is not owned by run %q",
			owner.pending.Root().RunID,
			item.ID(),
			request.runID,
		)
	}
	by := transcript.ResolutionOwnerCancel
	switch owner.ending.(type) {
	case run.TimedOut:
		by = transcript.ResolutionOwnerTimeout
	case run.Lost:
		by = transcript.ResolutionOwnerSuperseded
	}
	if (request.open.Type() == run.InterruptQuestion) != (item.Kind() == transcript.QuestionItem) {
		return fmt.Errorf("sessions: pending prompt %q changed kind", item.ID())
	}
	change, err := item.Withdraw(by, owner.finishedAt)
	if err != nil {
		return fmt.Errorf("sessions: withdraw prompt %q: %w", item.ID(), err)
	}
	p.items = append(p.items, change)
	delete(p.interrupts, item.ID())
	return nil
}

func (p *parkedTerminalItemProjection) validateComplete() error {
	if len(p.interrupts) != 0 {
		return fmt.Errorf(
			"sessions: terminalize parked run tree %q: transcript is missing an interrupt item",
			p.owner.pending.Root().RunID,
		)
	}
	if len(p.drained) != 0 {
		return fmt.Errorf(
			"sessions: terminalize parked run tree %q: transcript is missing %d drained tool items",
			p.owner.pending.Root().RunID,
			len(p.drained),
		)
	}
	return nil
}

func (p parkedRunTerminalization) terminalDrainedItem(item transcript.Item) (transcript.Replacement, error) {
	if _, present := item.ToolCall(); item.SessionID() != p.sessionID || !present {
		return transcript.Replacement{}, fmt.Errorf(
			"sessions: terminalize parked run tree %q: drained tool item %q is not a tool call of this session",
			p.pending.Root().RunID,
			item.ID(),
		)
	}
	switch item.Status() {
	case transcript.ItemRunning:
		settled, err := item.AbandonToolCall(tool.Failure{Kind: tool.FailureCanceled}, p.finishedAt)
		if err != nil {
			return transcript.Replacement{}, fmt.Errorf(
				"sessions: terminalize parked tool call %q: %w",
				item.ID(),
				err,
			)
		}
		return settled, nil
	default:
		return transcript.Replacement{}, fmt.Errorf(
			"sessions: terminalize parked run tree %q: drained tool item %q is %s",
			p.pending.Root().RunID,
			item.ID(),
			item.Status(),
		)
	}
}
