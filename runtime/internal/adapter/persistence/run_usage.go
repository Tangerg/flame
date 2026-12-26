package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var importedUsage = sqljson.New[runUsageRow]("imported_usage").OrNull()

const contextTokens = `(SELECT input_tokens FROM model_calls
	WHERE run_id = r.run_id AND use = '` + string(flamemodel.Interaction) + `' AND input_tokens IS NOT NULL
	ORDER BY started_at DESC, id DESC LIMIT 1)`

// runUsage adds up the model calls of the Runs r that selection picks.
func (db *database) runUsage(ctx context.Context, selection string, args ...any) (map[identity.RunID]sessions.RunUsage, error) {
	usage := make(map[identity.RunID]sessions.RunUsage)
	if err := db.eachRow(ctx, `SELECT r.run_id, r.imported_usage, COALESCE(`+contextTokens+`, 0) FROM runs AS r WHERE `+selection, args, func(row scanRow) error {
		var id identity.RunID
		var imported *runUsageRow
		var used sessions.RunUsage
		err := row.Scan(&id, importedUsage.Into(&imported), &used.ContextTokens)
		if err == nil && imported != nil {
			used, err = imported.usage()
		}
		usage[id] = used
		return err
	}); err != nil {
		return nil, fmt.Errorf("sqlite: read Run usage: %w", err)
	}
	if err := db.eachRow(ctx, `SELECT r.run_id, `+callResultColumns+`
		FROM runs AS r JOIN model_calls AS m ON m.run_id = r.run_id
		WHERE r.imported_usage IS NULL AND (`+selection+`)`, args, func(row scanRow) error {
		var id identity.RunID
		result, err := scanCallResult(row, &id)
		if err != nil {
			return err
		}
		used := usage[id]
		used.Summary, err = used.Add(result)
		usage[id] = used
		return err
	}); err != nil {
		return nil, fmt.Errorf("sqlite: add up Run usage: %w", err)
	}
	return usage, nil
}

func scanCallResult(row scanRow, leading ...any) (modelcall.Result, error) {
	var result callResultRow
	if err := row.Scan(append(leading, result.columns()...)...); err != nil {
		return modelcall.Result{}, err
	}
	return result.result()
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

func (row runUsageRow) usage() (sessions.RunUsage, error) {
	cost, err := modelcall.RestoreCost(row.CostNanoUSD)
	if err != nil {
		return sessions.RunUsage{}, err
	}
	usage := sessions.RunUsage{
		Summary: modelcall.Summary{
			Calls: row.Calls, Completed: row.Completed, Failed: row.Failed, Unknown: row.Unknown,
			Reported: row.Reported, Priced: row.Priced,
			Tokens: modelcall.Tokens{Input: row.Input, Output: row.Output, Reasoning: row.Reasoning, CacheRead: row.CacheRead, CacheWrite: row.CacheWrite},
			Cost:   cost,
		},
		ContextTokens: row.ContextTokens,
	}
	return usage, usage.Validate()
}
