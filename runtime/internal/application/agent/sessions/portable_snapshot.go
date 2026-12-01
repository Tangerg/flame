package sessions

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	"github.com/Tangerg/flame/packages/go-sdk/extension"

	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/scope/core/chat"
)

var ErrInvalidPortableSnapshot = errors.New("sessions: invalid portable snapshot")

type PortableSnapshot struct {
	Session     PortableSession
	Messages    []chat.Message
	Items       []transcript.Item
	Runs        []PortableRun
	ToolResults []PortableToolResult
	Plan        []plan.Step
	PlanSource  extension.ContributionSource
}

type PortableToolResult struct {
	ItemID    identity.ItemID
	Blob      transcript.ToolResultBlob
	ModelOnly bool
}

type PortableSession struct {
	ID        identity.SessionID
	Title     string
	CWD       string
	Selection flamemodel.Selection
	CreatedAt time.Time
	UpdatedAt time.Time
	Favorite  bool
}

type PortableRun struct {
	SessionID         identity.SessionID
	ID                identity.RunID
	SpawnedByItemID   identity.ItemID
	ParentRunID       identity.RunID
	RootRunID         identity.RunID
	Selection         flamemodel.Selection
	Ending            run.Ending
	UnresolvedEffects []run.UnresolvedEffect
	Metrics           run.Metrics
	ContextTokens     int64
	Capabilities      *run.Capabilities
	MaxModelCalls     int64
	CreatedAt         time.Time
	FinishedAt        time.Time
	UpdatedAt         time.Time
	MessageMark       run.MessageMark
}

func (p PortableRun) rootID() identity.RunID {
	if !p.RootRunID.IsZero() {
		return p.RootRunID
	}
	return p.ID
}

func (p PortableRun) lineage() (run.Lineage, error) {
	lineage, err := run.NewLineage(p.SpawnedByItemID, p.ParentRunID, p.RootRunID)
	if err != nil {
		return run.Lineage{}, err
	}
	if lineage.IsRoot() {
		if p.Capabilities == nil {
			return run.Lineage{}, fmt.Errorf("root run %q carries no capabilities", p.ID)
		}
		if _, known := p.MessageMark.Count(); !known {
			return run.Lineage{}, fmt.Errorf("root run %q carries no conversation watermark", p.ID)
		}
		return lineage, nil
	}
	if p.Capabilities != nil {
		return run.Lineage{}, fmt.Errorf("child run %q carries capabilities of its own", p.ID)
	}
	return lineage, nil
}

func (p PortableSnapshot) CanonicalSnapshot() (Snapshot, error) {
	restoredSession, err := p.Session.session()
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: Session: %w", ErrInvalidPortableSnapshot, err)
	}
	snapshot := Snapshot{
		HistorySnapshot: HistorySnapshot{
			Session:     restoredSession,
			Messages:    cloneSnapshotMessages(p.Messages),
			Items:       append([]transcript.Item(nil), p.Items...),
			ToolResults: make([]transcript.ToolResultBlob, 0, len(p.ToolResults)),
			Runs:        make([]run.Run, 0, len(p.Runs)),
		},
		Plan: slices.Clone(p.Plan), PlanSource: p.PlanSource,
	}
	capabilitySets := make(map[identity.RunID]run.Capabilities, len(p.Runs))
	for _, portable := range p.Runs {
		if portable.Capabilities != nil {
			capabilitySets[portable.ID] = *portable.Capabilities
		}
	}
	for _, portable := range p.Runs {
		lineage, err := portable.lineage()
		if err != nil {
			return Snapshot{}, fmt.Errorf("%w: %w", ErrInvalidPortableSnapshot, err)
		}
		if _, known := capabilitySets[portable.rootID()]; !known {
			return Snapshot{}, fmt.Errorf("%w: run %q names root %q, which this archive does not contain",
				ErrInvalidPortableSnapshot, portable.ID, portable.rootID())
		}
		restored, err := run.Restore(run.Snapshot{
			SessionID:      portable.SessionID,
			ID:             portable.ID,
			Lineage:        lineage,
			ModelSelection: portable.Selection,
			Lifecycle: run.Termination{
				Ending: portable.Ending, UnresolvedEffects: portable.UnresolvedEffects,
				FinishedAt: portable.FinishedAt, MessageMark: portable.MessageMark,
			},
			Metrics:       portable.Metrics,
			ContextTokens: portable.ContextTokens,
			Capabilities:  capabilitySets[portable.ID],
			MaxModelCalls: portable.MaxModelCalls,
			CreatedAt:     portable.CreatedAt,
			UpdatedAt:     portable.UpdatedAt,
		})
		if err != nil {
			return Snapshot{}, fmt.Errorf("%w: run %q: %w", ErrInvalidPortableSnapshot, portable.ID, err)
		}
		snapshot.Runs = append(snapshot.Runs, restored)
	}
	if err := bindPortableToolResults(&snapshot, p.ToolResults); err != nil {
		return Snapshot{}, fmt.Errorf("%w: %w", ErrInvalidPortableSnapshot, err)
	}
	if err := snapshot.Validate(); err != nil {
		return Snapshot{}, fmt.Errorf("%w: %w", ErrInvalidPortableSnapshot, err)
	}
	return snapshot, nil
}

func (p PortableSession) session() (session.Session, error) {
	workspace, err := session.NewWorkspace(p.CWD)
	if err != nil {
		return session.Session{}, err
	}
	return session.Restore(session.Snapshot{
		ID: p.ID, Title: p.Title, Workspace: workspace, Selection: p.Selection,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		Favorite: p.Favorite, Revision: 1,
	})
}

func bindPortableToolResults(snapshot *Snapshot, results []PortableToolResult) error {
	items := make(map[identity.ItemID]int, len(snapshot.Items))
	for index, item := range snapshot.Items {
		if _, duplicate := items[item.ID()]; duplicate {
			return fmt.Errorf("sessions: portable snapshot contains duplicate item %q", item.ID())
		}
		if call, present := item.ToolCall(); present && call.Invocation.Offload != nil {
			return fmt.Errorf("sessions: portable item %q duplicates its tool-result binding", item.ID())
		}
		items[item.ID()] = index
	}
	for _, result := range results {
		blob := result.Blob
		index, found := items[result.ItemID]
		if !found {
			return fmt.Errorf("sessions: portable tool result %q references unknown item %q", blob.ID, result.ItemID)
		}
		item := &snapshot.Items[index]
		itemSnapshot := item.Snapshot()
		call, isToolCall := item.ToolCall()
		if !isToolCall {
			return fmt.Errorf("sessions: portable tool result %q references non-tool item %q", blob.ID, item.ID())
		}
		call.Invocation.Offload = &transcript.ToolResultRef{ID: blob.ID, ModelOnly: result.ModelOnly}
		itemSnapshot.Body = call
		restored, err := transcript.RestoreItem(itemSnapshot)
		if err != nil {
			return fmt.Errorf("sessions: bind portable tool result %q: %w", blob.ID, err)
		}
		*item = restored
		snapshot.ToolResults = append(snapshot.ToolResults, blob)
	}
	return nil
}

func (s Snapshot) PortableSnapshot() (PortableSnapshot, error) {
	if err := s.ValidateToolResults(); err != nil {
		return PortableSnapshot{}, err
	}
	portable := PortableSnapshot{
		Session: PortableSession{
			ID:        s.Session.ID(),
			Title:     s.Session.Title(),
			CWD:       s.Session.Workspace().Path(),
			Selection: s.Session.Selection(),
			CreatedAt: s.Session.CreatedAt(),
			UpdatedAt: s.Session.UpdatedAt(),
			Favorite:  s.Session.Favorite(),
		},
		Messages:    cloneSnapshotMessages(s.Messages),
		Items:       slices.Clone(s.Items),
		ToolResults: make([]PortableToolResult, 0, len(s.ToolResults)),
		Plan:        slices.Clone(s.Plan), PlanSource: s.PlanSource,
		Runs: make([]PortableRun, 0, len(s.Runs)),
	}
	blobs := make(map[transcript.ToolResultID]transcript.ToolResultBlob, len(s.ToolResults))
	for _, blob := range s.ToolResults {
		blobs[blob.ID] = blob
	}
	for index, item := range s.Items {
		if call, present := item.ToolCall(); present && call.Invocation.Offload != nil {
			portable.ToolResults = append(portable.ToolResults, PortableToolResult{
				ItemID: item.ID(), Blob: blobs[call.Invocation.Offload.ID], ModelOnly: call.Invocation.Offload.ModelOnly,
			})
			call.Invocation.Offload = nil
			projection := item.Snapshot()
			projection.Body = call
			projected, err := transcript.RestoreItem(projection)
			if err != nil {
				return PortableSnapshot{}, fmt.Errorf("sessions: project portable item %q: %w", item.ID(), err)
			}
			portable.Items[index] = projected
		}
	}
	for _, run := range s.Runs {
		ending, terminal := run.Ending()
		if !terminal {
			return PortableSnapshot{}, fmt.Errorf("sessions: terminal run %q has no outcome", run.ID())
		}
		portableRun := PortableRun{
			SessionID:         run.SessionID(),
			ID:                run.ID(),
			SpawnedByItemID:   run.Lineage().SpawnedByItemID(),
			ParentRunID:       run.Lineage().ParentRunID(),
			RootRunID:         run.Lineage().RootRunID(),
			Selection:         run.ModelSelection(),
			Ending:            ending,
			UnresolvedEffects: run.UnresolvedEffects(),
			Metrics:           run.Metrics(),
			ContextTokens:     run.ContextTokens(),
			MaxModelCalls:     run.MaxModelCalls(),
			CreatedAt:         run.CreatedAt(),
			FinishedAt:        run.FinishedAt(),
			UpdatedAt:         run.UpdatedAt(),
			MessageMark:       run.MessageMark(),
		}
		if run.Lineage().IsRoot() {
			capabilities := run.Capabilities()
			portableRun.Capabilities = &capabilities
		}
		portable.Runs = append(portable.Runs, portableRun)
	}
	return portable, nil
}
