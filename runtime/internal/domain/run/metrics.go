package run

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

type Metrics struct {
	usage            *accounting.Usage
	partial          bool
	unreportedModels []string
	steps            int
	activeDuration   time.Duration
}

func RestoreMetrics(usage *accounting.Usage, partial bool, steps int, activeDuration time.Duration) (Metrics, error) {
	metrics := Metrics{steps: steps, activeDuration: activeDuration, partial: partial}
	if usage != nil {
		owned := *usage
		metrics.usage = &owned
	}
	if err := metrics.Validate(); err != nil {
		return Metrics{}, err
	}
	return metrics, nil
}

func RestoreUnreportedMetrics(models []string, steps int, duration time.Duration) (Metrics, error) {
	m := Metrics{unreportedModels: slices.Clone(models), steps: steps, activeDuration: duration}
	if len(models) == 0 || len(models) > steps || !slices.IsSorted(models) {
		return Metrics{}, errors.New("run: invalid unreported model identities")
	}
	for i, model := range models {
		if _, err := flamemodel.NewModelIdentity(model); err != nil {
			return Metrics{}, err
		}
		if i > 0 && models[i-1] == model {
			return Metrics{}, errors.New("run: duplicate unreported model")
		}
	}
	if err := m.Validate(); err != nil {
		return Metrics{}, err
	}
	return m, nil
}

func (m Metrics) Partial() bool { return m.partial }

func (m Metrics) UnreportedModels() []string { return slices.Clone(m.unreportedModels) }

func (m Metrics) WithActiveDuration(duration time.Duration) (Metrics, error) {
	m.activeDuration = duration
	if err := m.Validate(); err != nil {
		return Metrics{}, err
	}
	return m, nil
}

func (m Metrics) Validate() error {
	if m.partial && (m.usage == nil || m.steps < 2 || m.usage.Total().Cost != (accounting.Cost{})) {
		return errors.New("run: partial usage requires reported and unreported calls without a total price")
	}
	if m.steps < 0 || m.activeDuration < 0 {
		return errors.New("run: metrics must not be negative")
	}
	return nil
}

func (m Metrics) retainsUnreportedModels(previous []string) error {
	if len(previous) == 0 {
		return nil
	}
	if m.usage == nil {
		for _, model := range previous {
			if _, found := slices.BinarySearch(m.unreportedModels, model); !found {
				return errors.New("run: unreported model attribution disappeared")
			}
		}
		return nil
	}
	byModel := m.usage.ByModel()
	if byModel == nil {
		return nil
	}
	for _, model := range previous {
		if part, found := byModel[model]; !found || part.Cost != (accounting.Cost{}) {
			return errors.New("run: unreported model became priced or disappeared")
		}
	}
	return nil
}

func (m Metrics) ValidateAdvanceFrom(previous Metrics) error {
	if err := previous.Validate(); err != nil {
		return fmt.Errorf("run: previous metrics: %w", err)
	}
	if err := m.Validate(); err != nil {
		return err
	}
	if (previous.partial || previous.usage == nil && previous.steps > 0) && m.usage != nil && !m.partial {
		return errors.New("run: missing usage became complete")
	}
	if m.steps < previous.steps || m.activeDuration < previous.activeDuration {
		return errors.New("run: cumulative metrics regressed")
	}
	if err := m.retainsUnreportedModels(previous.unreportedModels); err != nil {
		return err
	}
	switch {
	case previous.usage != nil && m.usage == nil:
		return errors.New("run: cumulative usage disappeared")
	case previous.usage != nil:
		if err := m.usage.ValidateAdvanceFrom(*previous.usage); err != nil {
			return fmt.Errorf("run: usage: %w", err)
		}
	}
	return nil
}

func (m Metrics) Equal(other Metrics) bool {
	if m.partial != other.partial || m.steps != other.steps || m.activeDuration != other.activeDuration || !slices.Equal(m.unreportedModels, other.unreportedModels) {
		return false
	}
	if m.usage == nil || other.usage == nil {
		return m.usage == nil && other.usage == nil
	}
	return m.usage.Equal(*other.usage)
}

func (m Metrics) Usage() (accounting.Usage, bool) {
	if m.usage == nil {
		return accounting.Usage{}, false
	}
	return *m.usage, true
}

// Absence is never a zero price: a Run with no model call costs exactly zero,
// while dispatched calls without usage are unpriced.
func (m Metrics) Cost() (accounting.Cost, error) {
	if m.usage == nil {
		if m.steps == 0 {
			return accounting.NewCost(0)
		}
		return accounting.Cost{}, nil
	}
	return m.usage.Total().Cost, nil
}

func (m Metrics) Steps() int { return m.steps }

func (m Metrics) ActiveDuration() time.Duration { return m.activeDuration }

func (m Metrics) AccrueModelCall(endpoint modelref.EndpointObservation) (Metrics, error) {
	if err := m.Validate(); err != nil {
		return Metrics{}, err
	}
	call, err := endpoint.Usage()
	if err != nil {
		return Metrics{}, err
	}
	model := call.Model.Model()
	if m.steps == math.MaxInt {
		return Metrics{}, errors.New("run: model call count overflows")
	}
	if call.Tokens == nil {
		if m.usage != nil {
			usage, err := m.usage.Accrue(model, accounting.Totals{})
			if err != nil {
				return Metrics{}, err
			}
			m.usage = &usage
			m.partial = true
		} else if index, found := slices.BinarySearch(m.unreportedModels, model); !found {
			m.unreportedModels = slices.Insert(slices.Clone(m.unreportedModels), index, model)
		}
		m.steps++
		return m, nil
	}
	delta := accounting.Totals{Tokens: *call.Tokens, Cost: call.Cost}
	var usage accounting.Usage
	switch {
	case m.usage != nil:
		usage, err = m.usage.Accrue(model, delta)
	case m.steps > 0 && len(m.unreportedModels) == 0:
		delta.Cost = accounting.Cost{}
		usage, err = accounting.NewUsage(delta, nil)
	default:
		parts := map[string]accounting.Totals{model: delta}
		for _, prior := range m.unreportedModels {
			part := parts[prior]
			part.Cost = accounting.Cost{}
			parts[prior] = part
		}
		usage, err = accounting.AttributedUsage(parts)
	}
	if err != nil {
		return Metrics{}, err
	}
	m.partial = m.partial || m.steps > 0 && m.usage == nil
	m.unreportedModels = nil
	m.usage = &usage
	m.steps++
	return m, nil
}
