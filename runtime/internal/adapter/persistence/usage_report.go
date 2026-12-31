package persistence

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// The provider can identify the model that actually answered the request.
const effectiveModel = `COALESCE(NULLIF(m.served_model, ''), m.model)`

func usageSelection(f sessions.UsageFilter) (string, []any) {
	// The ledger retains charges after the exchange leaves visible_model_calls.
	from := ` FROM model_calls m WHERE m.started_at < ?`
	args := []any{f.Until.UnixNano()}
	if !f.From.IsZero() {
		from += " AND m.started_at >= ?"
		args = append(args, f.From.UnixNano())
	}
	for _, field := range []struct{ column, value string }{
		{"m.session_id", f.SessionID.String()},
		{"m.project_id", f.ProjectID.String()},
		{"m.run_id", f.RunID.String()},
		{"m.provider", f.Provider},
		{effectiveModel, f.Model},
	} {
		if field.value != "" {
			from += " AND " + field.column + " = ?"
			args = append(args, field.value)
		}
	}
	return from, args
}

func (s *ModelCallStore) Usage(ctx context.Context, f sessions.UsageFilter, offset, limit int) (sessions.UsageSnapshot, []sessions.UsageBucket, error) {
	from, args := usageSelection(f)
	var snapshot sessions.UsageSnapshot
	var buckets []sessions.UsageBucket
	err := s.db.read(ctx, func(ctx context.Context) error {
		var all runUsageRow
		var first, last int64
		var open string
		row := s.db.connection(ctx).QueryRowContext(ctx, `SELECT count(DISTINCT m.session_id), count(DISTINCT m.run_id),
            COALESCE(min(m.started_at), 0), COALESCE(max(m.started_at), 0),
            json_group_array(m.id ORDER BY m.id) FILTER (WHERE m.finished_at IS NULL), `+callTotals+from, args...)
		if err := row.Scan(all.totalColumns(&snapshot.Sessions, &snapshot.Runs, &first, &last, &open)...); err != nil {
			return fmt.Errorf("persistence: read usage totals: %w", err)
		}
		var err error
		snapshot.Totals, err = all.summary()
		if err != nil || len(f.GroupBy) == 0 {
			return err
		}

		// Settled charges cannot change or leave the ledger. Only an open
		// call can settle, switch models or disappear. Its ID and the total
		// count detect changes without hashing every settled charge.
		snapshot.Evidence = identity.DigestStrings(strconv.FormatInt(all.Calls, 10), open).String()
		if all.Calls == 0 {
			return nil
		}

		var b sessions.UsageBucket
		columns, positions, targets := usageGroups(f, first, last, &b)
		if len(targets) != len(f.GroupBy) {
			return fmt.Errorf("persistence: invalid usage grouping %v", f.GroupBy)
		}
		query := "SELECT " + columns + ", " + callTotals + from +
			" GROUP BY " + positions + " ORDER BY " + positions + " LIMIT ? OFFSET ?"
		var group runUsageRow
		scan := group.totalColumns(targets...)
		return s.db.eachRow(ctx, query, append(args, limit, offset), func(row scanRow) error {
			if err := row.Scan(scan...); err != nil {
				return fmt.Errorf("persistence: read usage bucket: %w", err)
			}
			summary, err := group.summary()
			if err != nil {
				return err
			}
			b.Summary = summary
			buckets = append(buckets, b)
			return nil
		})
	})
	return snapshot, buckets, err
}

// Group and order in the same canonical sequence, independent of the order
// in which the caller supplied the dimensions.
func usageGroups(f sessions.UsageFilter, first, last int64, b *sessions.UsageBucket) (columns, positions string, targets []any) {
	var fields, order []string
	for _, field := range []struct {
		dimension sessions.UsageDimension
		column    string
		target    *string
	}{
		{sessions.UsageDay, "", &b.Day},
		{sessions.UsageProvider, "m.provider", &b.Provider},
		{sessions.UsageModel, effectiveModel, &b.Model},
		{sessions.UsageUse, "m.use", &b.Use},
		{sessions.UsageSession, "COALESCE(m.session_id,'')", &b.SessionID},
		{sessions.UsageProject, "COALESCE(m.project_id,'')", &b.ProjectID},
	} {
		if !slices.Contains(f.GroupBy, field.dimension) {
			continue
		}
		if field.dimension == sessions.UsageDay {
			field.column = usageDay(first, last, f.Zone)
		}
		fields = append(fields, field.column)
		order = append(order, strconv.Itoa(len(fields)))
		targets = append(targets, field.target)
	}
	return strings.Join(fields, ","), strings.Join(order, ","), targets
}

// SQLite knows UTC. Go supplies the offset for each interval between zone
// transitions. Floor whole seconds before conversion so the nanosecond
// before midnight belongs to the previous day even before 1970.
func usageDay(first, last int64, zone *time.Location) string {
	const seconds = `m.started_at/1000000000 - (m.started_at%1000000000 < 0)`
	at := time.Unix(0, first).In(zone)
	through := time.Unix(0, last)
	var cases strings.Builder
	for {
		_, offset := at.Zone()
		_, end := at.ZoneBounds()
		if end.IsZero() || end.After(through) {
			if cases.Len() == 0 {
				return fmt.Sprintf("date(%s + %d,'unixepoch')", seconds, offset)
			}
			fmt.Fprintf(&cases, " ELSE %d END", offset)
			return "date(" + seconds + " + CASE" + cases.String() + ",'unixepoch')"
		}
		fmt.Fprintf(&cases, " WHEN m.started_at < %d THEN %d", end.UnixNano(), offset)
		at = end
	}
}
