package persistence

import (
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var importedUsage = sqljson.New[runUsageRow]("imported_usage").OrNull()

// SQLite's integer SUM checks overflow. NULL means no price was reported,
// whereas zero is a known price. Counting m.seq excludes empty left joins.
const callTotals = `count(m.seq),
    count(*) FILTER (WHERE m.state = '` + string(modelcall.Completed) + `'),
    count(*) FILTER (WHERE m.state = '` + string(modelcall.Failed) + `'),
    count(*) FILTER (WHERE m.state = '` + string(modelcall.Unknown) + `'),
    count(m.input_tokens), count(m.cost_nano_usd),
    COALESCE(sum(m.input_tokens), 0), COALESCE(sum(m.output_tokens), 0), COALESCE(sum(m.reasoning_tokens), 0),
    COALESCE(sum(m.cache_read_tokens), 0), COALESCE(sum(m.cache_write_tokens), 0), sum(m.cost_nano_usd)`

func (r *runUsageRow) totalColumns(prefix ...any) []any {
	return append(prefix, &r.Calls, &r.Completed, &r.Failed, &r.Unknown, &r.Reported, &r.Priced,
		&r.Input, &r.Output, &r.Reasoning, &r.CacheRead, &r.CacheWrite, &r.CostNanoUSD)
}

// Both the totals and the latest interaction read only the Run's own
// live calls. An imported Run can share its ID with retired charges.
const currentRunCall = `m.run_id = r.run_id AND m.request IS NOT NULL AND r.imported_usage IS NULL`
const runUsageJoin = ` LEFT JOIN model_calls m ON ` + currentRunCall
const runUsageColumns = `r.imported_usage,
    COALESCE((SELECT m.input_tokens FROM model_calls m WHERE ` + currentRunCall + `
        AND m.use = '` + string(flamemodel.Interaction) + `' AND m.input_tokens IS NOT NULL
        ORDER BY m.seq DESC LIMIT 1), 0), ` + callTotals

func scanRunWithUsage(row scanRow, extra ...any) (run.Run, sessions.RunUsage, error) {
	var local runUsageRow
	var imported *runUsageRow
	extra = append(extra, importedUsage.Into(&imported), &local.ContextTokens)
	value, err := scanRunRow(row, requirePendingSet, local.totalColumns(extra...)...)
	if err != nil {
		return value, sessions.RunUsage{}, err
	}
	if imported != nil {
		local = *imported
	}
	used, err := local.usage()
	return value, used, err
}

type runUsageRow struct {
	Calls         int64  `json:"calls,omitzero"`
	Completed     int64  `json:"completed,omitzero"`
	Failed        int64  `json:"failed,omitzero"`
	Unknown       int64  `json:"unknown,omitzero"`
	Reported      int64  `json:"reported,omitzero"`
	Priced        int64  `json:"priced,omitzero"`
	Input         int64  `json:"input,omitzero"`
	Output        int64  `json:"output,omitzero"`
	Reasoning     int64  `json:"reasoning,omitzero"`
	CacheRead     int64  `json:"cacheRead,omitzero"`
	CacheWrite    int64  `json:"cacheWrite,omitzero"`
	CostNanoUSD   *int64 `json:"costNanoUsd,omitzero"`
	ContextTokens int64  `json:"contextTokens,omitzero"`
}

func newRunUsageRow(usage sessions.RunUsage) runUsageRow {
	return runUsageRow{
		Calls: usage.Calls, Completed: usage.Completed, Failed: usage.Failed, Unknown: usage.Unknown,
		Reported: usage.Reported, Priced: usage.Priced,
		Input: usage.Tokens.Input, Output: usage.Tokens.Output, Reasoning: usage.Tokens.Reasoning,
		CacheRead: usage.Tokens.CacheRead, CacheWrite: usage.Tokens.CacheWrite,
		CostNanoUSD: usage.Cost.OptionalNanoUSD(), ContextTokens: usage.ContextTokens,
	}
}

func (r runUsageRow) usage() (sessions.RunUsage, error) {
	cost, err := modelcall.RestoreCost(r.CostNanoUSD)
	if err != nil {
		return sessions.RunUsage{}, err
	}
	usage := sessions.RunUsage{
		Summary: modelcall.Summary{
			Calls: r.Calls, Completed: r.Completed, Failed: r.Failed, Unknown: r.Unknown,
			Reported: r.Reported, Priced: r.Priced,
			Tokens: modelcall.Tokens{Input: r.Input, Output: r.Output, Reasoning: r.Reasoning, CacheRead: r.CacheRead, CacheWrite: r.CacheWrite},
			Cost:   cost,
		},
		ContextTokens: r.ContextTokens,
	}
	return usage, usage.Validate()
}

func (r runUsageRow) summary() (modelcall.Summary, error) {
	usage, err := r.usage()
	return usage.Summary, err
}
