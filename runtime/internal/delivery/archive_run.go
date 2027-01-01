package delivery

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func restoreArchiveRun(sessionID identity.SessionID, in protocol.ArchiveRun) (sessions.HistoryRun, error) {
	var empty sessions.HistoryRun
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
	root, err := identity.ParseRun(in.RootRunID)
	if err != nil {
		return empty, err
	}
	lineage, err := run.NewLineage(id, root, parent, spawn)
	if err != nil {
		return empty, err
	}
	var mark run.MessageMark
	if lineage.IsRoot() {
		n, err := archiveNumber(in.MessageMark)
		if err != nil {
			return empty, errors.New("invalid conversation position")
		}
		mark = run.MessageMarkAt(int(n))
	} else if in.MessageMark != "" || in.OpeningItemID != "" || len(in.RequiredFeatures) > 0 {
		return empty, errors.New("invalid child run")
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
		interruptType, ok := requestFeatures.domain(feature)
		if !ok {
			return empty, fmt.Errorf("unknown required feature %q", feature)
		}
		capabilities.InterruptTypes = append(capabilities.InterruptTypes, interruptType)
	}
	ending, err := restoreArchiveEnding(in.Outcome)
	if err != nil {
		return empty, err
	}
	termination := run.Termination{Ending: ending, MessageMark: mark}
	usage, err := restoreArchiveUsage(in)
	if err != nil {
		return empty, err
	}
	var active time.Duration
	if in.ActiveMS != "" {
		ms, err := archiveNumber(in.ActiveMS)
		if err != nil || ms > int64((1<<63-1)/time.Millisecond) {
			return empty, errors.New("invalid active duration")
		}
		active = time.Duration(ms) * time.Millisecond
	}
	snap := run.Snapshot{SessionID: sessionID, ID: id, Lineage: lineage, ModelSelection: selection, Lifecycle: termination, Capabilities: capabilities.Normalized(), Generation: run.Generation(in.Options.GenerationParams), CreatedAt: in.StartedAt, UpdatedAt: in.EndedAt, ActiveDuration: active}
	if in.Options.MaxModelCalls != nil {
		snap.MaxModelCalls = *in.Options.MaxModelCalls
	}
	if in.Compaction != nil {
		snap.Compaction = &run.CompactionRequest{Direction: in.Compaction.Direction}
	}
	value, err := run.Restore(snap)
	if err != nil {
		return empty, err
	}
	restored := sessions.HistoryRun{Run: value, Usage: usage}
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
		return run.TimedOut{}, nil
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

func restoreArchiveUsage(in protocol.ArchiveRun) (sessions.RunUsage, error) {
	sum := in.Usage
	usage := sessions.RunUsage{Summary: modelcall.Summary{
		Calls: sum.Calls, Completed: sum.Completed, Failed: sum.Failed, Unknown: sum.Unknown,
		Reported: sum.Reported, Priced: sum.Priced,
	}}
	counts := map[*int64]string{}
	if tokens := sum.Tokens; tokens != nil {
		counts[&usage.Tokens.Input], counts[&usage.Tokens.Output] = tokens.Input, tokens.Output
		counts[&usage.Tokens.CacheRead], counts[&usage.Tokens.CacheWrite] = tokens.CacheRead, tokens.CacheWrite
		counts[&usage.Tokens.Reasoning] = tokens.Reasoning
	}
	if in.ContextTokens != "" {
		counts[&usage.ContextTokens] = in.ContextTokens
	}
	for target, text := range counts {
		count, err := archiveNumber(text)
		if err != nil {
			return sessions.RunUsage{}, err
		}
		*target = count
	}
	if cost := sum.Cost; cost != nil {
		whole, part, _ := strings.Cut(cost.Amount, ".")
		if cost.Currency != "USD" || len(part) > 9 {
			return sessions.RunUsage{}, errors.New("invalid cost")
		}
		nano, err := strconv.ParseInt(whole+part+strings.Repeat("0", 9-len(part)), 10, 64)
		if err != nil {
			return sessions.RunUsage{}, err
		}
		if usage.Cost, err = modelcall.RestoreCost(&nano); err != nil {
			return sessions.RunUsage{}, err
		}
	}
	return usage, usage.Validate()
}
