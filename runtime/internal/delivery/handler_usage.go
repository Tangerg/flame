package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

var usageDimensions = wireVocabulary[sessions.UsageDimension, protocol.UsageDimension]{
	{sessions.UsageDay, protocol.UsageDay},
	{sessions.UsageProvider, protocol.UsageProvider},
	{sessions.UsageModel, protocol.UsageModel},
	{sessions.UsageUse, protocol.UsageUse},
	{sessions.UsageSession, protocol.UsageSession},
	{sessions.UsageProject, protocol.UsageProject},
}

func (h *handler) UsageReport(ctx context.Context, in protocol.UsageReportRequest) (*protocol.UsageReport, error) {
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
	if in.Provider != "" && flamemodel.ValidateProviderIdentity(in.Provider) != nil {
		return nil, protocol.ErrInvalidParams
	}
	if in.Model != "" && flamemodel.ValidateSelection(in.Provider, in.Model, "") != nil {
		return nil, protocol.ErrInvalidParams
	}
	zone, err := time.LoadLocation(in.Zone)
	if err != nil {
		return nil, protocol.ErrRangeInvalid
	}
	filter := sessions.UsageFilter{SessionID: sessionID, ProjectID: projectID, RunID: runID, Provider: in.Provider, Model: in.Model, Zone: zone}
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
		dimension, known := usageDimensions.domain(group)
		if !known || slices.Contains(filter.GroupBy, dimension) {
			return nil, protocol.ErrInvalidParams
		}
		filter.GroupBy = append(filter.GroupBy, dimension)
	}
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	report, err := h.Queries.UsageReport(ctx, filter, limit, position)
	if errors.Is(err, sessions.ErrUsageRange) {
		return nil, protocol.ErrRangeInvalid
	}
	if err != nil {
		return nil, wireSessionError(wirePageError(err))
	}
	out := &protocol.UsageReport{ObservedAt: report.ObservedAt, Until: report.Until, Zone: zone.String(),
		Totals: presentUsage(report.Totals), Sessions: report.Sessions, Runs: report.Runs,
		Page: *protocol.NewPageWithCursor(make([]protocol.UsageBucket, len(report.Page.Rows)), h.pageCursor(ctx, report.Page.NextCursor))}
	if in.From != nil {
		out.From = &filter.From
	}
	for i, b := range report.Page.Rows {
		out.Data[i] = presentUsageBucket(b)
	}
	return out, nil
}

func presentUsage(sum modelcall.Summary) protocol.UsageSummary {
	out := protocol.UsageSummary{
		Calls: sum.Calls, Completed: sum.Completed, Failed: sum.Failed, Unknown: sum.Unknown,
		Reported: sum.Reported, Priced: sum.Priced, Cost: presentCost(sum.Cost),
	}
	if sum.Reported > 0 {
		out.Tokens = &protocol.TokenUsage{
			Input: tokenCount(sum.Tokens.Input), Output: tokenCount(sum.Tokens.Output),
			CacheRead: tokenCount(sum.Tokens.CacheRead), CacheWrite: tokenCount(sum.Tokens.CacheWrite), Reasoning: tokenCount(sum.Tokens.Reasoning),
		}
	}
	return out
}

func presentReportedTokens(usage *chat.Usage) *protocol.TokenUsage {
	if usage == nil {
		return nil
	}
	reported := func(count *int64) string {
		if count == nil {
			return ""
		}
		return tokenCount(*count)
	}
	return &protocol.TokenUsage{
		Input: tokenCount(usage.InputTokens), Output: tokenCount(usage.OutputTokens),
		CacheRead: reported(usage.CacheReadInputTokens), CacheWrite: reported(usage.CacheWriteInputTokens), Reasoning: reported(usage.ReasoningTokens),
	}
}

func tokenCount(count int64) string { return strconv.FormatInt(count, 10) }

func presentCost(cost modelcall.Cost) *protocol.Money {
	nano, priced := cost.NanoUSD()
	if !priced {
		return nil
	}
	amount := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%09d", nano/1e9, nano%1e9), "0"), ".")
	return &protocol.Money{Currency: "USD", Amount: amount}
}

func presentUsageBucket(b sessions.UsageBucket) protocol.UsageBucket {
	return protocol.UsageBucket{
		Day: b.Day, Provider: b.Provider, Model: b.Model, Use: protocol.ModelUse(b.Use), SessionID: b.SessionID, ProjectID: b.ProjectID,
		UsageSummary: presentUsage(b.Summary),
	}
}
