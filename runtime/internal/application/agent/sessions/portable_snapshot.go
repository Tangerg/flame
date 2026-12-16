package sessions

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/sdk/go/extension"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
)

var ErrInvalidPortableSnapshot = errors.New("sessions: invalid portable snapshot")

type PortableSnapshot struct {
	Session     PortableSession
	Messages    []chat.Message
	Items       []transcript.Item
	Runs        []PortableRun
	ToolResults []transcript.ToolResultBlob
	Plan        []plan.Step
	PlanSource  extension.ContributionSource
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
			Items:       slices.Clone(p.Items),
			ToolResults: slices.Clone(p.ToolResults),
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

func (s Snapshot) PortableSnapshot() (PortableSnapshot, error) {
	if err := s.Validate(); err != nil {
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
		ToolResults: slices.Clone(s.ToolResults),
		Plan:        slices.Clone(s.Plan), PlanSource: s.PlanSource,
		Runs: make([]PortableRun, 0, len(s.Runs)),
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
