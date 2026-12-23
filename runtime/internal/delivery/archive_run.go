package delivery

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func restoreArchiveRun(sessionID identity.SessionID, in protocol.ArchiveRun) (run.Run, error) {
	var empty run.Run
	id, err := identity.ParseRun(in.ID)
	if err != nil {
		return empty, err
	}
	parent, err := identity.ParseOptionalRun(in.ParentRunID)
	if err != nil {
		return empty, err
	}
	spawn, err := identity.ParseOptionalItem(in.SpawnedByItemID)
	if err != nil {
		return empty, err
	}
	var root identity.RunID
	var mark run.MessageMark
	if parent.IsZero() {
		n, err := archiveNumber(in.MessageMark)
		if err != nil || in.RootRunID != in.ID {
			return empty, errors.New("invalid root or conversation position")
		}
		mark = run.MessageMarkAt(int(n))
	} else {
		root, err = identity.ParseRun(in.RootRunID)
		if err != nil || in.MessageMark != "" || in.OpeningItemID != "" || len(in.RequiredFeatures) > 0 {
			return empty, errors.New("invalid child run")
		}
	}
	lineage, err := run.NewLineage(spawn, parent, root)
	if err != nil {
		return empty, err
	}
	selection, err := selectionFromWire(in.Model)
	if err != nil {
		return empty, err
	}
	var capabilities run.Capabilities
	for _, feature := range in.RequiredFeatures {
		if feature == protocol.FeatureChildRuns {
			capabilities.ChildRuns = true
			continue
		}
		kind, ok := requestFeatures.domain(feature)
		if !ok {
			return empty, fmt.Errorf("unknown required feature %q", feature)
		}
		capabilities.InterruptTypes = append(capabilities.InterruptTypes, kind)
	}
	ending, err := restoreArchiveEnding(in.Outcome)
	if err != nil {
		return empty, err
	}
	termination := run.Termination{Ending: ending, FinishedAt: in.EndedAt, MessageMark: mark}
	for _, record := range in.Effects {
		if record.State != protocol.EffectUnknown || record.Problem == nil || record.Subject == nil {
			return empty, errors.New("invalid unresolved effect")
		}
		cause, ok := unresolvedCauses.domain(protocol.UnresolvedEffectCause(record.Problem.Code))
		if !ok {
			return empty, errors.New("invalid unresolved effect cause")
		}
		config := run.UnresolvedEffectConfig{EffectID: record.ID, Cause: cause, Detail: record.Problem.Message}
		switch {
		case record.Kind == "process" && record.Subject.Type == "process":
			config.ProcessID = record.Subject.ID
		case record.Kind == "modelCall" && record.Subject.Type == "Invocation":
			config.ModelCallID = record.Subject.ID
		default:
			return empty, errors.New("invalid unresolved effect subject")
		}
		effect, err := run.NewUnresolvedEffect(config)
		if err != nil {
			return empty, err
		}
		termination.UnresolvedEffects = append(termination.UnresolvedEffects, effect)
	}
	metrics, err := restoreArchiveUsage(in)
	if err != nil {
		return empty, err
	}
	snap := run.Snapshot{SessionID: sessionID, ID: id, Lineage: lineage, ModelSelection: selection, Lifecycle: termination, Capabilities: capabilities.Normalized(), Generation: run.Generation(in.Options.GenerationParams), CreatedAt: in.StartedAt, UpdatedAt: in.EndedAt, Metrics: metrics}
	if in.Options.MaxModelCalls != nil {
		snap.MaxModelCalls = *in.Options.MaxModelCalls
	}
	if in.ContextTokens != "" {
		snap.ContextTokens, err = archiveNumber(in.ContextTokens)
		if err != nil {
			return empty, err
		}
	}
	restored, err := run.Restore(snap)
	if err != nil {
		return empty, err
	}
	check, err := archiveRun(restored, in.OpeningItemID)
	if err != nil || !equivalentJSON(check, in) {
		return empty, errors.New("inconsistent run evidence")
	}
	return restored, nil
}

func restoreArchiveEnding(value protocol.Outcome) (run.Ending, error) {
	switch value.Kind {
	case runoutcome.Completed:
		return run.Completed{}, nil
	case runoutcome.Canceled:
		return run.Canceled{Detail: value.Detail}, nil
	case runoutcome.TimedOut:
		if value.Problem != nil {
			return run.TimedOut{Detail: value.Problem.Message}, nil
		}
	case runoutcome.Lost:
		if reason, ok := lossReasons.domain(value.LossReason); ok {
			return run.Lost{Loss: run.Loss{Reason: reason, Detail: value.Detail}}, nil
		}
	case runoutcome.Failed:
		if problem := value.Problem; problem != nil {
			kind, ok := runFailureKinds.domain(problem.Code)
			if !ok {
				break
			}
			retry, err := run.RetryAfterFromSeconds(int(problem.RetryAfterMS / 1000))
			if err != nil {
				return nil, err
			}
			return run.Failed{Failure: run.Failure{Kind: kind, Detail: problem.Message, RetryAfter: retry}}, nil
		}
	}
	return nil, errors.New("invalid terminal run outcome")
}

func restoreArchiveUsage(in protocol.ArchiveRun) (run.Metrics, error) {
	value := in.Usage
	var active time.Duration
	if in.ActiveMS != "" {
		ms, err := archiveNumber(in.ActiveMS)
		if err != nil || ms > int64((1<<63-1)/time.Millisecond) {
			return run.Metrics{}, errors.New("invalid active duration")
		}
		active = time.Duration(ms) * time.Millisecond
	}

	if value.Completeness == protocol.UsageUnknown {
		return run.RestoreMetrics(nil, false, in.Steps, active)
	}
	var total accounting.Totals
	tokens := &total.Tokens
	for target, text := range map[*int64]string{&tokens.InputTokens: value.Input, &tokens.OutputTokens: value.Output, &tokens.ReasoningTokens: value.Reasoning, &tokens.CacheReadTokens: value.CacheRead, &tokens.CacheWriteTokens: value.CacheWrite} {
		count, err := archiveNumber(text)
		if err != nil {
			return run.Metrics{}, err
		}
		*target = count
	}
	if cost := value.Cost; cost != nil {
		whole, part, _ := strings.Cut(cost.Amount, ".")
		if cost.Currency != "USD" || len(part) > 9 {
			return run.Metrics{}, errors.New("invalid cost")
		}
		nano, err := strconv.ParseInt(whole+part+strings.Repeat("0", 9-len(part)), 10, 64)
		if err != nil {
			return run.Metrics{}, err
		}
		total.Cost, err = accounting.CostFromOptionalNanoUSD(&nano)
		if err != nil {
			return run.Metrics{}, err
		}
	}
	usage, err := accounting.NewUsage(total, nil)
	if err != nil {
		return run.Metrics{}, err
	}
	return run.RestoreMetrics(&usage, value.Completeness == protocol.UsagePartial, in.Steps, active)
}
