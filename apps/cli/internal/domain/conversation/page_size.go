package conversation

import (
	"cmp"
	"fmt"
)

const (
	DefaultPageRows = 20
	MaximumPageRows = 100
)

// The zero value requests the default catalog page. Explicit limits are checked at input.
type PageSize struct{ rows int }

func NewPageSize(rows int) (PageSize, error) {
	if rows < 1 || rows > MaximumPageRows {
		return PageSize{}, fmt.Errorf("catalog page size is invalid: rows must be between 1 and %d", MaximumPageRows)
	}
	return PageSize{rows: rows}, nil
}

func MaximumPageSize() PageSize { return PageSize{rows: MaximumPageRows} }

func (p PageSize) Rows() int { return cmp.Or(p.rows, DefaultPageRows) }
