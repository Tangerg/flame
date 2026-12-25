package runs

import (
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

func (r *reducer) parkedRun(active time.Duration) (run.Run, error) {
	worked, err := r.cfg.Opened.Worked(active)
	if err != nil {
		return run.Run{}, err
	}
	return worked.Suspend(r.now())
}

func (r *reducer) finishedRun(ending run.Ending, active time.Duration) (run.Run, error) {
	worked, err := r.cfg.Opened.Worked(active)
	if err != nil {
		return run.Run{}, err
	}
	return worked.Terminate(run.Termination{Ending: ending, FinishedAt: r.now()})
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
	return run.LossUnresolvedModelCall, r.modelCall != nil
}
