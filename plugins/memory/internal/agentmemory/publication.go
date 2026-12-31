package agentmemory

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"time"
)

type Publication struct {
	project           string
	expectedWatermark int64
	state             State
	withdrawals       []Item
	proposals         []Content
}

func NewPublication(
	project string,
	expected State,
	through int64,
	observed []Item,
	contents []string,
	now time.Time,
) (Publication, error) {
	if err := ValidateProject(project); err != nil {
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
	publication := Publication{project: project, expectedWatermark: expected.Watermark, state: state}
	additions := make(map[string]struct{}, len(normalized))
	for _, text := range normalized {
		additions[text] = struct{}{}
	}
	for _, item := range observed {
		if item.project != project {
			return Publication{}, errors.New("agentmemory: curation item belongs to another target")
		}
		// A repeated fact keeps its original identity, even if the user edited or deleted it during curation.
		if _, keep := additions[item.content]; keep {
			delete(additions, item.content)
		} else if item.status == StatusPending && !item.pinned {
			publication.withdrawals = append(publication.withdrawals, item)
		}
	}
	for _, text := range normalized {
		if _, add := additions[text]; add {
			publication.proposals = append(publication.proposals, Content{text: text})
		}
	}
	return publication, nil
}

func (p Publication) Withdrawals() iter.Seq[Item]  { return slices.Values(p.withdrawals) }
func (p Publication) Proposals() iter.Seq[Content] { return slices.Values(p.proposals) }
func (p Publication) Project() string              { return p.project }
func (p Publication) ExpectedWatermark() int64     { return p.expectedWatermark }
func (p Publication) State() State                 { return p.state }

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
	return next, nil
}
