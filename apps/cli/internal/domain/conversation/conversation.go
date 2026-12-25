package conversation

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

var (
	ErrInvalidOpeningObservation = errors.New("invalid run opening observation")
	ErrOpeningRetired            = errors.New("accepted run material has been retired")
	errInvalidTransition         = errors.New("invalid conversation transition")
)

type Phase string

const (
	Idle    Phase = "idle"
	Running Phase = "running"
	Waiting Phase = "waiting"
)

func (c Phase) Valid() bool {
	return c == Idle || c == Running || c == Waiting
}

type Conversation struct {
	blocks     []Block
	plan       *protocol.Plan
	interrupts []Interrupt
	starting   bool
	runID      string
	runs       map[string]Run
	runOrder   []string
}

func New() *Conversation {
	return &Conversation{runs: make(map[string]Run)}
}

func (c *Conversation) ValidateInterruptReview(rootRunID string, interrupts []Interrupt) error {
	if c.Phase() != Waiting || c.RunID() != rootRunID || !InterruptsEqual(c.interrupts, interrupts) {
		return errors.New("interrupt review no longer matches the waiting root")
	}
	return nil
}

func (c *Conversation) Blocks() []Block {
	blocks := make([]Block, len(c.blocks))
	for index := range c.blocks {
		blocks[index] = c.blocks[index].Clone()
	}
	return blocks
}

func (c *Conversation) Plan() *protocol.Plan { return ClonePlan(c.plan) }

func (c *Conversation) PlanItems() []protocol.PlanStep {
	if c.plan == nil {
		return nil
	}
	return append([]protocol.PlanStep{}, c.plan.Steps...)
}

func (c *Conversation) Usage() Usage { return c.runs[c.RunID()].Usage.Clone() }

func (c *Conversation) Interrupts() []Interrupt { return CloneInterrupts(c.interrupts) }

func (c *Conversation) Outcome() Outcome { return c.runs[c.RunID()].Outcome.Clone() }

func (c *Conversation) Phase() Phase {
	if c.starting {
		return Running
	}
	switch c.runs[c.runID].Status {
	case protocol.RunStatusRunning:
		return Running
	case protocol.RunStatusWaiting:
		return Waiting
	default:
		return Idle
	}
}

// RunID is empty while a prompt has not become a Run yet.
func (c *Conversation) RunID() string {
	if c.starting {
		return ""
	}
	return c.runID
}

func (c *Conversation) Busy() bool { return c.Phase() != Idle }

func (c *Conversation) CurrentRun() (Run, bool) {
	if c == nil {
		return Run{}, false
	}
	run, exists := c.runs[c.RunID()]
	return run.Clone(), exists
}

func (c *Conversation) RunningDescendants() int {
	rootID := c.RunID()
	if rootID == "" {
		return 0
	}
	running := 0
	for id, run := range c.runs {
		if id != rootID && run.Lineage.RootRunID() == rootID && run.Status == protocol.RunStatusRunning {
			running++
		}
	}
	return running
}

func (c *Conversation) Runs() []Run {
	runs := make([]Run, 0, len(c.runOrder))
	for _, id := range c.runOrder {
		if run, exists := c.runs[id]; exists {
			runs = append(runs, run.Clone())
		}
	}
	return runs
}

func (c *Conversation) MatchesSnapshot(snapshot SessionSnapshot) bool {
	expected := New()
	if err := expected.RestoreSnapshot(snapshot); err != nil {
		return false
	}
	if len(c.blocks) != len(expected.blocks) {
		return false
	}
	for index := range c.blocks {
		if !c.blocks[index].Equal(expected.blocks[index]) {
			return false
		}
	}
	return equalPlans(c.plan, expected.plan) &&
		c.Usage().Equal(expected.Usage()) && InterruptsEqual(c.interrupts, expected.interrupts) &&
		c.Outcome().Equal(expected.Outcome()) && c.Phase() == expected.Phase() && c.RunID() == expected.RunID() && slices.EqualFunc(c.Runs(), expected.Runs(), Run.Equal)
}

func (c *Conversation) Starting() error {
	if c.Busy() {
		return fmt.Errorf("%w: conversation is already busy", errInvalidTransition)
	}
	c.starting = true
	return nil
}

// StopStarting leaves the conversation as it was before the prompt.
func (c *Conversation) StopStarting() error {
	if !c.starting {
		return fmt.Errorf("%w: conversation is not starting", errInvalidTransition)
	}
	c.starting = false
	return nil
}

func (c *Conversation) ClearPresentation() {
	c.blocks = nil
	c.plan = nil
	if c.Phase() == Idle {
		c.runID = ""
	}
}

func actionToken(action protocol.Action) string {
	if !action.Allowed || action.Condition == nil {
		return ""
	}
	return action.Condition.Token
}

func (c *Conversation) SteerCondition() string {
	if c.Phase() != Running {
		return ""
	}
	return actionToken(c.runs[c.RunID()].Actions.Steer)
}

func (c *Conversation) CancelCondition() string { return actionToken(c.runs[c.RunID()].Actions.Cancel) }
