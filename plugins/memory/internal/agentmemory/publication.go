package agentmemory

import (
	"errors"
	"fmt"
	"time"
)

type Publication struct {
	project           string
	expectedWatermark int64
	state             State
	contents          []string
	basis             map[ItemID]uint64
}

func NewPublication(
	project string,
	expected State,
	through int64,
	observed []Item,
	contents []string,
	now time.Time,
) (Publication, error) {
	if err := ValidateTarget(ScopeProject, project); err != nil {
		return Publication{}, err
	}
	state, err := expected.advance(through, now)
	if err != nil {
		return Publication{}, err
	}
	normalized, err := normalizeFactList(contents, MaxCurationProposals, "curation result")
	if err != nil {
		return Publication{}, err
	}
	if len(observed) > MaxVisiblePerTarget+MaxRejectedPerTarget {
		return Publication{}, errors.New("agentmemory: curation basis exceeds target bounds")
	}
	basis := make(map[ItemID]uint64, len(observed))
	for _, item := range observed {
		if err := validateGenerationItem(project, item); err != nil {
			return Publication{}, err
		}
		if _, duplicate := basis[item.id]; duplicate {
			return Publication{}, errors.New("agentmemory: curation basis repeats an item")
		}
		basis[item.id] = item.Revision()
	}
	return Publication{
		project: project, expectedWatermark: expected.Watermark, state: state, contents: normalized, basis: basis,
	}, nil
}

func (p Publication) Project() string { return p.project }

func (p Publication) ExpectedWatermark() int64 { return p.expectedWatermark }

func (p Publication) State() State { return p.state }

func (s State) advance(through int64, now time.Time) (State, error) {
	if err := s.Validate(); err != nil {
		return State{}, fmt.Errorf("agentmemory: publication expected state: %w", err)
	}
	next := State{Watermark: through, UpdatedAt: now.UTC()}
	if err := next.Validate(); err != nil {
		return State{}, fmt.Errorf("agentmemory: publication state: %w", err)
	}
	if through <= s.Watermark {
		return State{}, fmt.Errorf("agentmemory: publication watermark %d does not follow %d", through, s.Watermark)
	}
	if !s.UpdatedAt.IsZero() && next.UpdatedAt.Before(s.UpdatedAt) {
		return State{}, errors.New("agentmemory: publication update time precedes expected state")
	}
	return next, nil
}

func validateGenerationItem(project string, item Item) error {
	if item.scope != ScopeProject || item.project != project {
		return errors.New("agentmemory: generation item belongs to another target")
	}
	return nil
}
