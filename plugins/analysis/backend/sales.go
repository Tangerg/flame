package main

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/plugins/analysis/internal/wire"
	"github.com/Tangerg/frame/sdk/go/sqlite"
)

const maxCSVBytes = 64 * 1024
const maxSalesRows = 2000

type sale struct {
	month                 string
	revenue, refund, cost int64
}

var (
	errCSV      = errors.New("analysis: invalid sales CSV")
	errNoSales  = errors.New("analysis: the selected CSV has no valid sales rows")
	errRevision = errors.New("analysis: the dataset changed since it was inspected")
	errNotFound = errors.New("analysis: sales data or result not found in this project")
	errProject  = errors.New("analysis: invalid project")
	errHuman    = errors.New("analysis: a person must import or run sales analysis")
	decimalUSD  = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,2})?$`)
)

func parseSales(text string) ([]sale, []wire.Issue, error) {
	if len(text) > maxCSVBytes {
		return nil, nil, fmt.Errorf("%w: CSV exceeds %d bytes", errCSV, maxCSVBytes)
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, []string{"date", "revenue_usd", "refund_usd", "cost_usd"}) {
		return nil, nil, fmt.Errorf("%w: expected date,revenue_usd,refund_usd,cost_usd", errCSV)
	}
	var sales []sale
	issues := []wire.Issue{}
	for record := 0; ; record++ {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %v", errCSV, err)
		}
		if record >= maxSalesRows {
			return nil, nil, fmt.Errorf("%w: more than %d sales rows", errCSV, maxSalesRows)
		}
		line, _ := reader.FieldPos(0)
		if len(fields) != len(header) {
			issues = append(issues, wire.Issue{Line: line, Reason: "expected four columns"})
			continue
		}
		date, err := time.Parse(time.DateOnly, fields[0])
		if err != nil || date.Format(time.DateOnly) != fields[0] {
			issues = append(issues, wire.Issue{Line: line, Reason: "date must be YYYY-MM-DD"})
			continue
		}
		revenue, validRevenue := cents(fields[1])
		refund, validRefund := cents(fields[2])
		cost, validCost := cents(fields[3])
		if !validRevenue || !validRefund || !validCost {
			issues = append(issues, wire.Issue{Line: line, Reason: "amounts must be nonnegative USD decimals with at most two places"})
			continue
		}
		sales = append(sales, sale{month: date.Format("2006-01"), revenue: revenue, refund: refund, cost: cost})
	}
	return sales, issues, nil
}

func cents(amount string) (int64, bool) {
	if !decimalUSD.MatchString(amount) {
		return 0, false
	}
	dollars, decimals, _ := strings.Cut(amount, ".")
	integer, err := strconv.ParseInt(dollars+decimals+strings.Repeat("0", 2-len(decimals)), 10, 64)
	return integer, err == nil
}

const monthlySQL = `WITH monthly AS (
	SELECT month, COUNT(*) AS rows, SUM(revenue) AS revenue, SUM(refund) AS refund,
		SUM(cost) AS cost, SUM((cost * ? + 5000) / 10000) AS scenario_cost
	FROM sales
	GROUP BY month
)
SELECT month, rows, revenue, refund, cost, scenario_cost, revenue - refund - scenario_cost AS scenario_margin
FROM monthly
ORDER BY month`

func computeSales(ctx context.Context, sales []sale, parameters wire.Parameters) (months []wire.Month, totals wire.Amounts, definition wire.Definition, err error) {
	db, err := sqlite.OpenSchema(ctx, ":memory:", []string{
		`CREATE TABLE sales (month TEXT NOT NULL, revenue INTEGER NOT NULL, refund INTEGER NOT NULL, cost INTEGER NOT NULL)`,
	})
	if err != nil {
		return nil, totals, definition, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	var expected wire.Amounts
	if err := db.RunIndependentTx(ctx, func(ctx context.Context) error {
		for _, row := range sales {
			_, err := db.Executor(ctx).ExecContext(ctx, `INSERT INTO sales VALUES (?,?,?,?)`, row.month, row.revenue, row.refund, row.cost)
			if err != nil {
				return err
			}
			expected.Rows++
			expected.Revenue += row.revenue
			expected.Refund += row.refund
			expected.Cost += row.cost
		}
		return nil
	}); err != nil {
		return nil, totals, definition, err
	}
	var version string
	err = db.Read(ctx, func(reader sqlite.Reader) error {
		if err := reader.QueryRowContext(ctx, `SELECT sqlite_version()`).Scan(&version); err != nil {
			return err
		}
		rows, err := reader.QueryContext(ctx, monthlySQL, parameters.CostBasisPoints)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var month wire.Month
			if err := rows.Scan(&month.Month, &month.Rows, &month.Revenue, &month.Refund, &month.Cost, &month.ScenarioCost, &month.ScenarioMargin); err != nil {
				return err
			}
			months = append(months, month)
			totals.Rows += month.Rows
			totals.Revenue += month.Revenue
			totals.Refund += month.Refund
			totals.Cost += month.Cost
			totals.ScenarioCost += month.ScenarioCost
			totals.ScenarioMargin += month.ScenarioMargin
		}
		return rows.Err()
	})
	if err != nil {
		return nil, totals, definition, err
	}
	if totals.Rows != expected.Rows || totals.Revenue != expected.Revenue ||
		totals.Refund != expected.Refund || totals.Cost != expected.Cost ||
		totals.ScenarioMargin != totals.Revenue-totals.Refund-totals.ScenarioCost {
		return nil, totals, definition, errors.New("analysis: SQL result failed reconciliation")
	}
	return months, totals, wire.Definition{
		SQL: monthlySQL, Digest: fmt.Sprintf("%x", sha256.Sum256([]byte(monthlySQL))),
		Engine: "SQLite " + version, Units: "USD cents",
		Rounding: "Round each row's scenario cost half up to a cent, then sum.",
		Excluded: "Rows with missing or invalid fields are excluded and reported by line.",
	}, nil
}
