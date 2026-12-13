package conversation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

var (
	ErrInvalidOpeningObservation = errors.New("invalid run opening observation")
	ErrOpeningRetired            = errors.New("accepted run material has been retired")
	errUnknownBlock              = errors.New("unknown transcript block")
	errInvalidTransition         = errors.New("invalid conversation transition")
)

type EventAcceptance struct{ Applied bool }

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
	blocks     []transcriptBlock
	plan       *protocol.Plan
	interrupts []Interrupt

	starting              bool
	runID                 string
	segmentID             string
	checkpoint            string
	seen                  map[string]RunEvent
	runs                  map[string]Run
	runOrder              []string
	index                 map[string]int
	snapshotSegmentsByRun map[string]string
}

type transcriptBlock struct {
	Block
	preview *strings.Builder
}

func (b *transcriptBlock) appendText(text string) {
	if b.preview == nil {
		b.preview = new(strings.Builder)
		b.preview.WriteString(b.Text)
		b.Text = ""
	}
	b.preview.WriteString(text)
}

func (b *transcriptBlock) view() Block {
	view := b.Block
	if b.preview != nil {
		view.Text = b.preview.String()
	}
	return view
}

func New() *Conversation {
	return &Conversation{
		seen:  make(map[string]RunEvent),
		runs:  make(map[string]Run),
		index: make(map[string]int),
	}
}

func (c *Conversation) ValidateInterruptReview(rootRunID string, interrupts []Interrupt) error {
	if c.Phase() != Waiting || c.runID != rootRunID || !InterruptsEqual(c.interrupts, interrupts) {
		return errors.New("interrupt review no longer matches the waiting root")
	}
	return nil
}

func (c *Conversation) Blocks() []Block {
	blocks := make([]Block, len(c.blocks))
	for index := range c.blocks {
		blocks[index] = c.blocks[index].view().Clone()
	}
	return blocks
}

func (c *Conversation) Plan() *protocol.Plan { return ClonePlan(c.plan) }

func (c *Conversation) PlanItems() []protocol.PlanStep {
	if c.plan == nil || c.plan.State == nil {
		return nil
	}
	return append([]protocol.PlanStep{}, c.plan.State.Steps...)
}

func (c *Conversation) Usage() Usage {
	if c.runID == "" {
		return Usage{}
	}
	return c.runs[c.runID].Usage.Clone()
}

func (c *Conversation) Interrupts() []Interrupt { return CloneInterrupts(c.interrupts) }

func (c *Conversation) Outcome() Outcome {
	if c.runID == "" {
		return Outcome{}
	}
	return c.runs[c.runID].Outcome.Clone()
}

func (c *Conversation) Phase() Phase {
	if c.runID == "" {
		if c.starting {
			return Running
		}
		return Idle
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

func (c *Conversation) RunID() string { return c.runID }

func (c *Conversation) SegmentID() string { return c.segmentID }

func (c *Conversation) Checkpoint() string { return c.checkpoint }

func (c *Conversation) Busy() bool { return c.Phase() != Idle }

func (c *Conversation) CurrentRun() (Run, bool) {
	if c == nil || c.runID == "" {
		return Run{}, false
	}
	run, exists := c.runs[c.runID]
	return run.Clone(), exists
}

func (c *Conversation) RunningDescendants() int {
	if c.runID == "" {
		return 0
	}
	running := 0
	for id, run := range c.runs {
		if id != c.runID && run.Lineage.RootRunID() == c.runID && run.Status == protocol.RunStatusRunning {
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
		if !c.blocks[index].view().Equal(expected.blocks[index].view()) {
			return false
		}
	}
	return equalPlans(c.plan, expected.plan) &&
		c.Usage().Equal(expected.Usage()) && InterruptsEqual(c.interrupts, expected.interrupts) &&
		c.Outcome().Equal(expected.Outcome()) && c.Phase() == expected.Phase() && c.runID == expected.runID &&
		c.segmentID == expected.segmentID && slices.EqualFunc(c.Runs(), expected.Runs(), Run.Equal)
}

func (c *Conversation) Starting() error {
	if c.Busy() {
		return fmt.Errorf("%w: conversation is already busy", errInvalidTransition)
	}
	c.starting = true
	c.runID = ""
	c.segmentID = ""
	c.checkpoint = ""
	c.seen = make(map[string]RunEvent)
	c.interrupts = nil
	c.snapshotSegmentsByRun = nil
	return nil
}

func (c *Conversation) StopStarting() error {
	if c.runID != "" || !c.starting {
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
		c.starting = false
	}
	c.index = make(map[string]int)
}

func (c *Conversation) startBlock(block Block) error {
	c.ensureStorage()
	key := BlockKey(block.RunID, block.ID)
	if _, started := c.index[key]; started {
		return fmt.Errorf("%w: block %s started twice", errInvalidTransition, block.ID)
	}
	c.appendBlock(key, block)
	return nil
}

func (c *Conversation) completeBlock(block Block) error {
	c.ensureStorage()
	key := BlockKey(block.RunID, block.ID)
	at, started := c.index[key]
	if !started {
		c.appendBlock(key, block)
		return nil
	}
	if c.blocks[at].Status != BlockStatusRunning {
		return fmt.Errorf("%w: block %s completed twice", errInvalidTransition, block.ID)
	}
	if err := validateBlockIdentity(c.blocks[at].Block, block); err != nil {
		return err
	}
	c.blocks[at] = transcriptBlock{Block: block.Clone()}
	return nil
}

func (c *Conversation) appendBlock(key string, block Block) {
	c.index[key] = len(c.blocks)
	c.blocks = append(c.blocks, transcriptBlock{Block: block.Clone()})
}

func validateBlockIdentity(started, completed Block) error {
	if started.Kind != completed.Kind {
		return fmt.Errorf("%w: block %s changed kind from %s to %s", errInvalidTransition, completed.ID, started.Kind, completed.Kind)
	}
	if started.Kind != BlockTool {
		return nil
	}
	if started.Tool.Origin != completed.Tool.Origin {
		return fmt.Errorf("%w: tool block %s changed origin from %s to %s", errInvalidTransition, completed.ID, started.Tool.Origin, completed.Tool.Origin)
	}
	if started.Tool.Name != completed.Tool.Name {
		return fmt.Errorf("%w: tool block %s changed name from %q to %q", errInvalidTransition, completed.ID, started.Tool.Name, completed.Tool.Name)
	}
	return nil
}

func (c *Conversation) ensureStorage() {
	if c.seen == nil {
		c.seen = make(map[string]RunEvent)
	}
	if c.index == nil {
		c.index = make(map[string]int)
	}
	if c.runs == nil {
		c.runs = make(map[string]Run)
	}
}

func (c *Conversation) rememberRun(run Run) {
	if _, exists := c.runs[run.ID]; !exists {
		c.runOrder = append(c.runOrder, run.ID)
	}
	c.runs[run.ID] = run.Clone()
}

func (c *Conversation) hasOpenBlocksForRun(runID string) bool {
	for _, block := range c.blocks {
		if block.Status == BlockStatusRunning && block.RunID == runID {
			return true
		}
	}
	return false
}

func (c *Conversation) requireRunRunning(runID, action string) error {
	run, exists := c.runs[runID]
	if !exists || run.Status != protocol.RunStatusRunning {
		return fmt.Errorf("%w: cannot %s without active run %s", errInvalidTransition, action, runID)
	}
	return nil
}
