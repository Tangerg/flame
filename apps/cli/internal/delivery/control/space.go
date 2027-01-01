package control

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/grid"
)

const (
	CompactColumns = 80
	spacedRows     = 24
	Gutters        = 4
)

// PageColumn centers up to columns of the terminal between its gutters.
func PageColumn(space image.Point, columns int) image.Rectangle {
	gutters := min(Gutters, max(0, space.X-CompactColumns))
	width := min(space.X-gutters, columns)
	return grid.Area((space.X-width)/2, 0, width, space.Y)
}

// RowGap sets the conversation and the composer apart from the rows around
// them.
func RowGap(rows int) int {
	if rows < spacedRows {
		return 0
	}
	return 1
}
