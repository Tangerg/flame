package terminal

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/dustin/go-humanize"
)

type usageScreens struct {
	screenHost
	service Usage
}

func (u *usageScreens) ShowUsage(sessionID, argument string) error {
	request := protocol.UsageReportRequest{GroupBy: []protocol.UsageDimension{protocol.UsageDay, protocol.UsageProvider, protocol.UsageModel, protocol.UsageUse, protocol.UsageProject}}
	argument = strings.TrimSpace(argument)
	window := "all time"
	if argument != "" && !isAllArgument(argument) {
		days, err := strconv.Atoi(argument)
		if err != nil || days <= 0 || days > 365000 {
			return errCommandUsage
		}
		request.From = new(time.Now().UTC().AddDate(0, 0, -days))
		window = fmt.Sprintf("last %d days", days)
	}
	u.reader.show(&readerQuery{subject: "the usage", read: func(ctx context.Context) (readerDocument, error) {
		totals := factTable{columns: append([]factColumn{{}}, usageColumns...)}
		if sessionID != "" {
			session, err := u.service.ReportUsage(ctx, protocol.UsageReportRequest{SessionID: sessionID, From: request.From})
			if err != nil {
				return readerDocument{}, err
			}
			totals.rows = append(totals.rows, append([]string{"Current session"}, usageCells(session.Totals)...))
		}
		var traversal pagination.Traversal
		buckets := factTable{columns: append([]factColumn{{title: "Day (UTC)"}, {title: "Model"}, {title: "Purpose"}, {title: "Project"}}, usageColumns...)}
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
				buckets.rows = append(buckets.rows, append([]string{bucket.Day, bucket.Provider + "/" + bucket.Model, modelPurpose(bucket.Use), bucket.ProjectID}, usageCells(bucket.UsageSummary)...))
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
	{title: "Calls", number: true},
	{title: "Input", number: true},
	{title: "Output", number: true},
	{title: "Cache read", number: true},
	{title: "Cache write", number: true},
	{title: "Reasoning", number: true},
	{title: "Estimated cost", number: true},
	{title: "Note"},
}

func modelPurpose(use protocol.ModelUse) string {
	switch use {
	case protocol.ModelUseInteraction:
		return "conversation"
	case protocol.ModelUseUtility:
		return "background work"
	case protocol.ModelUseIndependent:
		return "plugin"
	default:
		return string(use)
	}
}

func usageCells(usage protocol.UsageSummary) []string {
	var tokens protocol.TokenUsage
	if usage.Tokens != nil {
		tokens = *usage.Tokens
	}
	cells := []string{humanize.Comma(usage.Calls)}
	for _, amount := range []string{tokens.Input, tokens.Output, tokens.CacheRead, tokens.CacheWrite, tokens.Reasoning} {
		cells = append(cells, format.Digits(amount))
	}
	var cost string
	if usage.Cost != nil {
		cost = format.Amount(*usage.Cost)
	}
	running := usage.Calls - usage.Completed - usage.Failed - usage.Unknown
	var gaps []string
	for _, gap := range []struct {
		count int64
		state string
	}{
		{running, "running"},
		{usage.Failed, "failed"},
		{usage.Unknown, "unconfirmed"},
		// Neither a running call nor one without usage can have a price.
		{usage.Calls - usage.Reported - running, "without usage"},
		{usage.Reported - usage.Priced, "without a price"},
	} {
		if gap.count > 0 {
			gaps = append(gaps, humanize.Comma(gap.count)+" "+gap.state)
		}
	}
	return append(cells, cost, strings.Join(gaps, format.Separator))
}
