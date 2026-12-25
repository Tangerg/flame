package runs

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

func (r *reducer) parkedRun() (run.Run, error) {
	updatedAt := r.now()
	current, err := r.progressedRun(updatedAt)
	if err != nil {
		return run.Run{}, fmt.Errorf("project Run: %w", err)
	}
	return current.Suspend(updatedAt)
}

func (r *reducer) progressedRun(updatedAt time.Time) (run.Run, error) {
	metrics, err := r.metrics()
	if err != nil {
		return run.Run{}, err
	}
	return r.cfg.Opened.AdvanceProgress(metrics, r.contextTokens, updatedAt)
}

func (r *reducer) metrics() (run.Metrics, error) {
	activeDuration := r.cfg.Opened.Metrics().ActiveDuration()
	if r.segmentDuration < 0 || (r.segmentDuration > 0 && activeDuration > time.Duration(math.MaxInt64)-r.segmentDuration) {
		return run.Metrics{}, errors.New("segment active duration is invalid or overflows")
	}
	return r.accrued.WithActiveDuration(activeDuration + r.segmentDuration)
}

func (r *reducer) finishedRun(ending run.Ending) (run.Run, error) {
	finishedAt := r.now()
	current, err := r.progressedRun(finishedAt)
	if err != nil {
		return run.Run{}, err
	}
	return current.Terminate(run.Termination{Ending: ending, FinishedAt: finishedAt})
}

// settledEnding is lost for a Run that leaves a call without a known outcome,
// however its process reported the end.
func (r *reducer) settledEnding(reported run.Ending) run.Ending {
	reason, unresolved := r.unresolvedWork()
	if !unresolved {
		return reported
	}
	loss := run.Loss{Reason: reason}
	switch reported := reported.(type) {
	case run.Failed:
		loss.Detail = strings.TrimSpace(reported.Failure.Detail)
	case run.Lost:
		loss.Detail = reported.Loss.Detail
	}
	return run.Lost{Loss: loss}
}

func (r *reducer) unresolvedWork() (run.LossReason, bool) {
	for _, call := range r.tools {
		if call.effect != toolcontract.EffectSafe {
			return run.LossUnresolvedEffects, true
		}
	}
	return run.LossUnresolvedModelCall, len(r.modelCalls) > 0
}
