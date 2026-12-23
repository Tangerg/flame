package terminal

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type usageScreens struct {
	screenHost
	service Usage
}

const costUnavailable = "cost unavailable"

func (u *usageScreens) ShowUsage(sessionID, argument string) error {
	request := protocol.UsageReportRequest{GroupBy: []protocol.UsageDimension{protocol.UsageDay, protocol.UsageProvider, protocol.UsageModel, protocol.UsageOrigin, protocol.UsageProject}}
	argument = strings.TrimSpace(argument)
	window := "all time"
	if argument != "" && !isAllArgument(argument) {
		days, err := strconv.Atoi(argument)
		if err != nil || days <= 0 || days > 365000 {
			return errors.New("usage: /usage [positive-days|all]")
		}
		request.From = new(time.Now().UTC().AddDate(0, 0, -days))
		window = fmt.Sprintf("last %d days", days)
	}
	u.reader.show(&readerQuery{status: "loading runtime usage", read: func(ctx context.Context) (readerDocument, error) {
		var sections []toolSection
		if sessionID != "" {
			session, err := u.service.ReportUsage(ctx, protocol.UsageReportRequest{SessionID: sessionID, From: request.From})
			if err != nil {
				return readerDocument{}, err
			}
			sections = append(sections, toolSection{Title: "Current session", Style: toolSectionCode, Text: usageReportText(session.Totals)})
		}
		var traversal pagination.Traversal
		var lines []string
		var detail string
		query := request
		for {
			query.Cursor = traversal.Cursor()
			page, err := u.service.ReportUsage(ctx, query)
			if err != nil {
				return readerDocument{}, err
			}
			if traversal.Pages() == 0 {
				sections = append(sections, toolSection{Title: "Runtime total", Style: toolSectionCode, Text: usageReportText(page.Totals)})
				detail = fmt.Sprintf("%s · %d attempts · %d associated sessions · %d associated runs", window, page.Totals.Coverage.Possible, page.Sessions, page.Runs)
			}
			for _, bucket := range page.Data {
				label := strings.TrimSpace(bucket.Day + "  " + bucket.Provider + "/" + bucket.Model + "  " + bucket.Origin + "  " + bucket.ProjectID)
				lines = append(lines, label+"  "+usageReportText(bucket))
			}
			if err := traversal.Advance(page.NextCursor); err != nil {
				return readerDocument{}, err
			}
			if traversal.Cursor() == "" {
				break
			}
		}
		if len(lines) > 0 {
			sections = append(sections, toolSection{Title: "By UTC day, model, origin and project", Style: toolSectionCode, Text: strings.Join(lines, "\n")})
		}
		return readerDocument{Title: "Runtime usage", Detail: detail, Sections: sections}, nil
	}})
	return nil
}

func usageReportText(bucket protocol.UsageBucket) string {
	c := bucket.Coverage
	parts := []string{fmt.Sprintf("usage recorded %d/%d", c.Reported, c.Possible)}
	tokens := bucket.Tokens
	for _, measure := range []struct{ label, amount string }{{"input", tokens.Input}, {"output", tokens.Output}, {"cache read", tokens.CacheRead}, {"cache write", tokens.CacheWrite}, {"reasoning", tokens.Reasoning}} {
		if measure.amount != "" {
			parts = append(parts, measure.label+" "+measure.amount)
		}
	}
	for _, cost := range bucket.Cost {
		parts = append(parts, "recorded "+format.Amount(cost))
	}
	for _, cost := range bucket.Estimated {
		parts = append(parts, "estimated "+format.Amount(cost))
	}
	if c.Unpriced > 0 {
		parts = append(parts, fmt.Sprintf("unpriced %d", c.Unpriced))
	}
	parts = append(parts, fmt.Sprintf("started %d  · failed %d  · unknown %d", c.Possible-c.Settled-c.Failed-c.Unknown, c.Failed, c.Unknown))
	return strings.Join(parts, "  · ")
}
