package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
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
	limit, position, err := s.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	report, err := s.usage.Report(ctx, filter, limit, position)
	if errors.Is(err, sessions.ErrUsageRange) {
		return nil, protocol.ErrRangeInvalid
	}
	if err != nil {
		return nil, wireSessionErr(wirePageError(err))
	}
	out := &protocol.UsageReport{ObservedAt: report.ObservedAt, Until: report.Until, Zone: report.Zone,
		Totals: presentUsageBucket(report.Totals), Sessions: report.Sessions, Runs: report.Runs,
		Page: *protocol.NewPageWithCursor(make([]protocol.UsageBucket, len(report.Page.Rows)), s.pageCursor(ctx, report.Page.NextCursor))}
	if in.From != nil {
		out.From = &filter.From
	}
	for i, b := range report.Page.Rows {
		out.Data[i] = presentUsageBucket(b)
	}
	return out, nil
}

func usageCompleteness(reported, partial bool) protocol.UsageCompleteness {
	switch {
	case !reported:
		return protocol.UsageUnknown
	case partial:
		return protocol.UsagePartial
	default:
		return protocol.UsageComplete
	}
}

func presentTokenUsage(tokens accounting.Tokens, cost accounting.Cost, completeness protocol.UsageCompleteness) protocol.TokenUsage {
	usage := protocol.TokenUsage{Completeness: completeness}
	if completeness != protocol.UsageUnknown {
		usage.Input = strconv.FormatInt(tokens.InputTokens, 10)
		usage.Output = strconv.FormatInt(tokens.OutputTokens, 10)
		usage.Reasoning = strconv.FormatInt(tokens.ReasoningTokens, 10)
		usage.CacheRead = strconv.FormatInt(tokens.CacheReadTokens, 10)
		usage.CacheWrite = strconv.FormatInt(tokens.CacheWriteTokens, 10)
	}
	if nano, priced := cost.NanoUSD(); priced {
		usage.Cost = new(presentUSD(nano))
	}
	return usage
}

func presentUSD(nano int64) protocol.Money {
	amount := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%09d", nano/1e9, nano%1e9), "0"), ".")
	return protocol.Money{Currency: "USD", Amount: amount}
}

func presentUsageBucket(b sessions.UsageBucket) protocol.UsageBucket {
	return protocol.UsageBucket{
		Day: b.Day, Provider: b.Provider, Model: b.Model, Origin: b.Origin, SessionID: b.SessionID, ProjectID: b.ProjectID,
		Tokens:   presentTokenUsage(b.Tokens, b.Cost, usageCompleteness(b.Reported > 0, b.Reported < b.Possible)),
		Coverage: protocol.UsageCoverage{Possible: b.Possible, Settled: b.Settled, Failed: b.Failed, Unknown: b.Unknown, Reported: b.Reported, Priced: b.Priced},
	}
}
