package delivery

import (
	"context"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) UsageReport(ctx context.Context, in protocol.UsageReportRequest) (*protocol.UsageReport, error) {
	sessionID, err := optionalSessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	projectID, err := wireIdentity("projectId", in.ProjectID, identity.ParseOptionalProject)
	if err != nil {
		return nil, err
	}
	runID, err := wireIdentity("runId", in.RunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	if in.Provider != "" && model.ValidateProviderIdentity(in.Provider) != nil || in.Model != "" && model.ValidateSelection(in.Provider, in.Model, "") != nil {
		return nil, protocol.ErrInvalidParams
	}
	filter := sessions.UsageFilter{SessionID: sessionID, ProjectID: projectID, RunID: runID, Provider: in.Provider, Model: in.Model, Zone: in.Zone}
	if in.From != nil {
		if in.From.IsZero() {
			return nil, protocol.ErrRangeInvalid
		}
		filter.From = in.From.UTC()
	}
	if in.Until != nil {
		if in.Until.IsZero() {
			return nil, protocol.ErrRangeInvalid
		}
		filter.Until = in.Until.UTC()
	}
	for _, group := range in.GroupBy {
		if slices.Contains(filter.GroupBy, string(group)) {
			return nil, protocol.ErrInvalidParams
		}
		filter.GroupBy = append(filter.GroupBy, string(group))
	}
	limit, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	report, err := s.usage.Report(ctx, filter, limit, in.Cursor)
	if errors.Is(err, sessions.ErrUsageRange) {
		return nil, protocol.ErrRangeInvalid
	}
	if err != nil {
		return nil, wireSessionErr(wirePageError(err))
	}
	out := &protocol.UsageReport{ObservedAt: report.ObservedAt, Until: report.Until, Zone: report.Zone,
		Totals: presentUsageBucket(report.Totals), Sessions: report.Sessions, Runs: report.Runs,
		Page: *protocol.NewPageWithCursor(make([]protocol.UsageBucket, len(report.Page.Rows)), report.Page.NextCursor)}
	if in.From != nil {
		out.From = &filter.From
	}
	for i, b := range report.Page.Rows {
		out.Data[i] = presentUsageBucket(b)
	}
	return out, nil
}

func presentTokenUsage(value accounting.Tokens, completeness protocol.UsageCompleteness) protocol.TokenUsage {
	tokens := protocol.TokenUsage{Completeness: completeness}
	if completeness != protocol.UsageUnknown {
		tokens.Input = strconv.FormatInt(value.InputTokens, 10)
		tokens.Output = strconv.FormatInt(value.OutputTokens, 10)
		tokens.Reasoning = strconv.FormatInt(value.ReasoningTokens, 10)
		tokens.CacheRead = strconv.FormatInt(value.CacheReadTokens, 10)
		tokens.CacheWrite = strconv.FormatInt(value.CacheWriteTokens, 10)
	}
	return tokens
}

func presentUSD(nano int64) protocol.Money {
	amount := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%09d", nano/1e9, nano%1e9), "0"), ".")
	return protocol.Money{Currency: "USD", Amount: amount}
}

func presentUsageBucket(b sessions.UsageBucket) protocol.UsageBucket {
	completeness := protocol.UsageUnknown
	if b.Reported != 0 {
		completeness = protocol.UsagePartial
		if b.Reported == b.Possible {
			completeness = protocol.UsageComplete
		}
	}
	tokens := presentTokenUsage(b.Tokens, completeness)
	out := protocol.UsageBucket{Day: b.Day, Provider: b.Provider, Model: b.Model, Origin: b.Origin, SessionID: b.SessionID, ProjectID: b.ProjectID, CallCount: b.Calls, Tokens: tokens, Cost: []protocol.Money{}, Estimated: []protocol.Money{},
		Coverage: protocol.UsageCoverage{Possible: b.Possible, Settled: b.Settled, Failed: b.Failed, Unknown: b.Unknown,
			Reported: b.Reported, Missing: b.Possible - b.Reported, Estimated: b.Estimated, Unpriced: b.Possible - b.Estimated}}
	if nano, known := b.Estimate.NanoUSD(); known {
		out.Estimated = []protocol.Money{presentUSD(nano)}
	}
	return out
}
