package terminal

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type usageScreens struct {
	screenHost
	service Usage
}

const costUnavailable = "cost unavailable"

func (u *usageScreens) ShowUsage(sessionID, argument string) error {
	request, err := usageSummaryRequest(argument)
	if err != nil {
		return err
	}
	u.reader.show(&readerQuery{status: "loading runtime usage", read: func(ctx context.Context) (readerDocument, error) {
		var session *protocol.SessionUsage
		if sessionID != "" {
			usage, err := u.service.SessionUsage(ctx, sessionID)
			if err != nil {
				return readerDocument{}, err
			}
			session = &usage
		}
		summary, err := u.service.Summary(ctx, request)
		if err != nil {
			return readerDocument{}, err
		}
		return usageDocument(request, session, summary), nil
	}})
	return nil
}

func usageSummaryRequest(argument string) (protocol.UsageSummaryRequest, error) {
	argument = strings.TrimSpace(argument)
	if argument == "" || isAllArgument(argument) {
		return protocol.UsageSummaryRequest{}, nil
	}
	days, err := strconv.Atoi(argument)
	if err != nil || days <= 0 {
		return protocol.UsageSummaryRequest{}, errors.New("usage: /usage [positive-days|all]")
	}
	return protocol.UsageSummaryRequest{SinceDays: &days}, nil
}

func usageDocument(request protocol.UsageSummaryRequest, session *protocol.SessionUsage, summary protocol.UsageSummary) readerDocument {
	window := "all time"
	if request.SinceDays != nil {
		window = fmt.Sprintf("last %d days", *request.SinceDays)
	}
	var sections []toolSection
	if session != nil {
		sections = append(sections, toolSection{Title: "Current session", Style: toolSectionCode, Text: usageReportText(session.RecordedUsage)})
	}
	sections = append(sections, toolSection{Title: "Runtime total", Style: toolSectionCode, Text: usageReportText(summary.RecordedUsage)})
	sections = appendUsageBreakdown(sections, "By provider", summary.ByProvider)
	sections = appendUsageBreakdown(sections, "By model", summary.ByModel)
	sections = appendUsageBreakdown(sections, "By day", summary.ByDay)
	sections = appendUsageBreakdown(sections, "By origin", summary.ByOrigin)
	sections = appendUsageBreakdown(sections, "By scope", summary.ByScope)
	return readerDocument{
		Title: "Runtime usage", Detail: fmt.Sprintf("%s · %d attempts · %d associated sessions · %d associated runs", window, summary.Coverage.Calls, summary.Sessions, summary.Runs),
		Sections: sections,
	}
}

func appendUsageBreakdown(sections []toolSection, title string, buckets []protocol.UsageBucket) []toolSection {
	if len(buckets) == 0 {
		return sections
	}
	lines := make([]string, 0, len(buckets))
	for _, bucket := range buckets {
		line := bucket.Key + "  " + usageReportText(bucket.RecordedUsage)
		lines = append(lines, line)
	}
	return append(sections, toolSection{Title: title, Style: toolSectionCode, Text: strings.Join(lines, "\n")})
}

func usageTotalsText(totals protocol.ModelUsage) string {
	parts := []string{
		"input " + format.Thousands(totals.InputTokens),
		"output " + format.Thousands(totals.OutputTokens),
	}
	if totals.CacheReadTokens > 0 {
		parts = append(parts, "cache read "+format.Thousands(totals.CacheReadTokens))
	}
	if totals.CacheWriteTokens > 0 {
		parts = append(parts, "cache write "+format.Thousands(totals.CacheWriteTokens))
	}
	if totals.ReasoningTokens > 0 {
		parts = append(parts, "reasoning "+format.Thousands(totals.ReasoningTokens))
	}
	if totals.CostUSD != nil {
		parts = append(parts, format.USD(*totals.CostUSD))
	} else {
		parts = append(parts, costUnavailable)
	}
	return strings.Join(parts, "  · ")
}

func usageReportText(usage protocol.RecordedUsage) string {
	text := "known " + usageTotalsText(usage.Total)
	if usage.RecordedCostUSD != nil {
		text += "  · recorded price subtotal " + format.USD(*usage.RecordedCostUSD)
	}
	return text + fmt.Sprintf("  · usage recorded %d/%d  · priced %d/%d  · started %d  · unknown %d", usage.Coverage.ReportedCalls, usage.Coverage.Calls, usage.Coverage.PricedCalls, usage.Coverage.Calls, usage.Coverage.StartedCalls, usage.Coverage.UnknownCalls)
}
