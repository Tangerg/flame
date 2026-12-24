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
		totals := factTable{columns: append([]factColumn{{}}, usageColumns...)}
		if sessionID != "" {
			session, err := u.service.ReportUsage(ctx, protocol.UsageReportRequest{SessionID: sessionID, From: request.From})
			if err != nil {
				return readerDocument{}, err
			}
			totals.rows = append(totals.rows, append([]string{"Current session"}, usageCells(session.Totals)...))
		}
		var traversal pagination.Traversal
		buckets := factTable{columns: append([]factColumn{{title: "Day (UTC)"}, {title: "Model"}, {title: "Origin"}, {title: "Project"}}, usageColumns...)}
		var detail string
		query := request
		for {
			query.Cursor = traversal.Cursor()
			page, err := u.service.ReportUsage(ctx, query)
			if err != nil {
				return readerDocument{}, err
			}
			if traversal.Pages() == 0 {
				totals.rows = append(totals.rows, append([]string{"Runtime total"}, usageCells(page.Totals)...))
				detail = strings.Join([]string{window, countedNoun(page.Sessions, "session"), countedNoun(page.Runs, "run")}, format.Separator)
			}
			for _, bucket := range page.Data {
				buckets.rows = append(buckets.rows, append([]string{bucket.Day, bucket.Provider + "/" + bucket.Model, bucket.Origin, bucket.ProjectID}, usageCells(bucket)...))
			}
			if err := traversal.Advance(page.NextCursor); err != nil {
				return readerDocument{}, err
			}
			if traversal.Cursor() == "" {
				break
			}
		}
		sections := []toolSection{totals.section("")}
		if len(buckets.rows) > 0 {
			sections = append(sections, buckets.section("By day and model"))
		}
		return readerDocument{Title: "Runtime usage", Detail: detail, Sections: sections}, nil
	}})
	return nil
}

var usageColumns = []factColumn{
	{title: "Requests", number: true},
	{title: "Input", number: true},
	{title: "Output", number: true},
	{title: "Cache read", number: true},
	{title: "Cache write", number: true},
	{title: "Reasoning", number: true},
	{title: "Cost", number: true},
	{title: "Note"},
}

func usageCells(bucket protocol.UsageBucket) []string {
	coverage, tokens := bucket.Coverage, bucket.Tokens
	cells := []string{format.Thousands(int64(coverage.Possible))}
	for _, amount := range []string{tokens.Input, tokens.Output, tokens.CacheRead, tokens.CacheWrite, tokens.Reasoning} {
		cells = append(cells, format.Digits(amount))
	}
	var costs []string
	for _, cost := range bucket.Cost {
		costs = append(costs, format.Amount(cost))
	}
	for _, cost := range bucket.Estimated {
		costs = append(costs, format.Amount(cost)+" estimated")
	}
	running := coverage.Possible - coverage.Settled - coverage.Failed - coverage.Unknown
	var gaps []string
	for _, gap := range []struct {
		count int
		state string
	}{
		{running, "running"},
		{coverage.Failed, "failed"},
		{coverage.Unknown, "unconfirmed"},
		// Neither a running request nor one without usage can have a price.
		{coverage.Missing - running, "without usage"},
		{coverage.Unpriced - coverage.Missing, "without a price"},
	} {
		if gap.count > 0 {
			gaps = append(gaps, format.Thousands(int64(gap.count))+" "+gap.state)
		}
	}
	return append(cells, strings.Join(costs, " + "), strings.Join(gaps, format.Separator))
}
