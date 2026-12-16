package scheduling

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Tangerg/flame/plugins/schedules/internal/schedule"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/samber/lo"
)

type WorkerStore interface {
	Due(context.Context, time.Time, int) ([]schedule.Schedule, error)
	Claim(context.Context, schedule.Claim) (bool, error)
	Pending(context.Context, schedule.OccurrenceKey, int) ([]schedule.Occurrence, error)
	PendingManual(context.Context, string, int) ([]schedule.ManualRun, error)
}

type Scanner struct {
	mu              sync.Mutex
	store           WorkerStore
	afterCommandID  string
	newIdentity     func() (identity.SessionID, identity.RunID, error)
	afterOccurrence schedule.OccurrenceKey
}

func NewScanner(store WorkerStore, newIdentity func() (identity.SessionID, identity.RunID, error)) (*Scanner, error) {
	if lo.IsNil(store) || newIdentity == nil {
		return nil, errors.New("schedules: scanner requires a firing store and Run identity generator")
	}
	return &Scanner{store: store, newIdentity: newIdentity}, nil
}

// Manual retries and pending occurrences take bounded shares of each dispatch
// batch, so newly due schedules always keep at least a quarter of it.
const (
	manualBatch  = schedule.MaximumDispatchBatch / 4
	pendingBatch = schedule.MaximumDispatchBatch / 2
)

func (s *Scanner) Scan(ctx context.Context, now time.Time, invocation framecall.Invocation) ([]schedule.RunRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := extension.ValidateInvocation(invocation); err != nil {
		return nil, err
	}
	manual, err := s.store.PendingManual(ctx, s.afterCommandID, manualBatch)
	if err != nil {
		return nil, err
	}
	if len(manual) < manualBatch {
		s.afterCommandID = ""
	} else {
		s.afterCommandID = manual[len(manual)-1].CommandID()
	}
	pending, err := s.store.Pending(ctx, s.afterOccurrence, pendingBatch)
	if err != nil {
		return nil, err
	}
	if len(pending) < pendingBatch {
		s.afterOccurrence = schedule.OccurrenceKey{}
	} else {
		s.afterOccurrence = pending[len(pending)-1].Key()
	}
	var requests []schedule.RunRequest
	for _, run := range manual {
		requests = append(requests, run)
	}
	for _, occurrence := range pending {
		requests = append(requests, occurrence)
	}
	due, err := s.store.Due(ctx, now, schedule.MaximumDispatchBatch-len(requests))
	if err != nil {
		return nil, err
	}
	for _, scheduled := range due {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sessionID, runID, err := s.newIdentity()
		if err != nil {
			return nil, err
		}
		claim, err := scheduled.Claim(sessionID, runID, now, invocation)
		if err != nil {
			return nil, err
		}
		claimed, err := s.store.Claim(ctx, claim)
		if err != nil {
			return nil, err
		}
		if claimed {
			requests = append(requests, claim.Occurrence())
		}
	}
	return requests, nil
}
