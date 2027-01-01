package reading

import (
	"image"
	"math"

	"github.com/Tangerg/oolong/ui/base"
)

// Page decides what a window shows of a conversation that keeps growing.
// A prompt that was sent goes to the top. What arrives is written into the rows
// that are left below it, so nothing moves until they are full. From then on the
// page follows the end, up to the start of a reply: that waits for the reader.
type Page struct {
	PageConfig

	// size is the window of the last frame, and rows how much of the window the
	// conversation fills in the next one.
	size image.Point
	rows int
	// at is the top of the window where the scroll position does not say so yet.
	at *place
	// opened is the prompt that went to the top.
	opened base.BlockID
	// last had lastRows rows in the last frame.
	last     base.BlockID
	lastRows int
	// passed is a reply that the reader was already left at the start of, or
	// taken to the end of.
	passed base.BlockID
	// waiting is set while the start of a reply waits for the reader.
	waiting bool
}

type PageConfig struct {
	Content *base.Transcript
	// Gap counts the empty rows above an item.
	Gap func(base.BlockID) int
	// Reply reports an item that is read from its start.
	Reply func(base.BlockID) bool
}

func NewPage(config PageConfig) *Page { return &Page{PageConfig: config} }

// place is a row of an item.
type place struct {
	item base.BlockID
	row  int
}

// upperPart is how far the start of a reply rises before it waits, and how much
// a long prompt keeps of the window.
func upperPart(rows int) int { return rows / 3 }

func (p *Page) itemRows(index, width int) int {
	if body := p.Content.ItemAt(index).Body(); body != nil {
		return body.HeightForWidth(width)
	}
	return 0
}

// rowsFrom counts the rows from a place to the end, up to limit.
func (p *Page) rowsFrom(from place, width, limit int) int {
	first := p.Content.BlockIndex(from.item)
	rows := max(1, p.itemRows(first, width)-from.row)
	for i := first + 1; i < p.Content.Len() && rows < limit; i++ {
		rows += p.itemRows(i, width)
	}
	return min(rows, limit)
}

func (p *Page) rowsBefore(place place, width int) int {
	rows := place.row
	for i := range p.Content.BlockIndex(place.item) {
		rows += p.itemRows(i, width)
	}
	return rows
}

// top is the row at the top of the window.
func (p *Page) top() (place, bool) {
	if p.at != nil {
		return *p.at, true
	}
	shown := p.Content.Layout()
	start, _, ok := shown.Extent(p.Content.FirstBlock())
	if !ok {
		return place{}, false
	}
	item, row, ok := shown.At(start + p.Content.Scroll().Offset())
	return place{item, row}, ok
}

// openedTop is where the window starts for the prompt that was sent last.
func (p *Page) openedTop(window image.Point) (place, bool) {
	index := p.Content.BlockIndex(p.opened)
	if index < 0 {
		return place{}, false
	}
	gap := p.Gap(p.opened)
	return place{p.opened, gap + max(0, p.itemRows(index, window.X)-gap-upperPart(window.Y))}, true
}

// Lay settles before a frame how much of the window the conversation fills.
func (p *Page) Lay(window image.Point) {
	p.rows = window.Y
	if window.X <= 0 || window.Y <= 0 || p.Content.Len() == 0 {
		return
	}
	rewrapped := p.size.X != window.X
	arrived := p.arrival(window.X)
	top, known := p.top()
	if !known {
		p.passed = p.last
		return
	}
	if !p.Content.Scroll().FollowingEnd() {
		// Only Oolong knows which row continues the first one at another width.
		if !rewrapped {
			p.rows = p.rowsFrom(top, window.X, window.Y)
		}
		return
	}
	rows := p.rowsFrom(top, window.X, math.MaxInt)
	if taller := window.Y - p.size.Y; p.size.Y > 0 && taller > 0 {
		// A taller window brings back what had scrolled out of it, but not
		// what came before the prompt.
		back := rows + taller
		if opened, ok := p.openedTop(window); ok {
			back = min(back, p.rowsFrom(opened, window.X, back))
		}
		rows = max(rows, back)
	}
	p.rows = min(rows, window.Y)
	if rows <= window.Y || rewrapped || arrived <= 0 || p.passed == p.last || !p.Reply(p.last) {
		return
	}
	if kept := min(rows, p.lastRows+upperPart(window.Y)); kept > window.Y {
		p.showFrom(p.rowsBefore(top, window.X)+rows-kept, window.X)
		p.passed, p.waiting = p.last, true
	}
}

// arrival counts the rows that the last item has gained since the last frame.
func (p *Page) arrival(width int) int {
	index := p.Content.Len() - 1
	last, before := p.Content.ItemAt(index).ID(), 0
	if last == p.last {
		before = p.lastRows
	}
	p.last = last
	p.lastRows = max(0, p.itemRows(index, width)-p.Gap(last))
	return p.lastRows - before
}

// Rows is how much of the window the conversation fills.
func (p *Page) Rows() int { return p.rows }

// Waiting reports a reply whose start waits for the reader.
func (p *Page) Waiting() bool { return p.waiting }

// Shown ends a frame that was drawn in the window.
func (p *Page) Shown(window image.Point) { p.size, p.at = window, nil }

// least is how many rows the window shows at the end of the conversation.
func (p *Page) least() int {
	if opened, ok := p.openedTop(p.size); ok {
		return p.rowsFrom(opened, p.size.X, p.size.Y)
	}
	return p.size.Y
}

// showFrom puts a row at the top of the window and leaves it there.
func (p *Page) showFrom(row, width int) {
	p.waiting = false
	p.Content.Scroll().Reveal(row, math.MaxInt)
	p.at = p.placeAt(row, width)
}

func (p *Page) placeAt(row, width int) *place {
	for i := range p.Content.Len() {
		rows := p.itemRows(i, width)
		if row < rows {
			return &place{p.Content.ItemAt(i).ID(), row}
		}
		row -= rows
	}
	return nil
}

// Folded brings earlier rows back where the reader has folded so much that the
// rest would leave the window empty.
func (p *Page) Folded() {
	top, known := p.top()
	if !known || p.size.Y <= 0 || p.rowsFrom(top, p.size.X, p.size.Y) >= p.least() {
		return
	}
	p.ToEnd()
	if p.at == nil {
		all := p.rowsFrom(place{item: p.Content.FirstBlock()}, p.size.X, math.MaxInt)
		p.at = p.placeAt(max(0, all-p.size.Y), p.size.X)
	}
}

// Show puts the start of an item at the top of the window.
func (p *Page) Show(item base.BlockID) {
	p.Content.RestoreReading(base.ReadingAnchor{}, item)
	p.at, p.waiting = &place{item: item}, false
}

// Open takes the reader to a prompt that was sent.
func (p *Page) Open(prompt base.BlockID) {
	p.opened = prompt
	p.ToEnd()
}

// ToEnd takes the reader to the end, from where new rows are followed.
func (p *Page) ToEnd() {
	p.at, p.waiting = nil, false
	if last := p.Content.ItemAt(p.Content.Len() - 1); last != nil {
		p.passed = last.ID()
	}
	if top, ok := p.openedTop(p.size); ok && p.rowsFrom(top, p.size.X, p.size.Y) < p.size.Y {
		p.at = &top
	}
	p.Content.Scroll().ToBottom()
}

func (p *Page) ToStart() {
	p.at, p.waiting = nil, false
	p.Content.Scroll().ToTop()
}

// By moves the window over the conversation, toward the end if rows is positive.
func (p *Page) By(rows int) {
	if rows == 0 {
		return
	}
	top, known := p.top()
	p.at, p.waiting = nil, false
	if rows < 0 || !known || p.size.Y <= 0 {
		p.Content.Scroll().By(rows)
		return
	}
	switch left := p.rowsFrom(top, p.size.X, p.size.Y+rows+1) - rows; {
	case left <= p.least():
		p.ToEnd()
	case left > p.size.Y:
		p.Content.Scroll().By(rows)
	default:
		p.showFrom(p.rowsBefore(top, p.size.X)+rows, p.size.X)
	}
}

// Pages moves by windows, less one row that stays in view.
func (p *Page) Pages(n int) { p.By(n * max(1, p.size.Y-1)) }

func (p *Page) HalfPages(n int) { p.By(n * max(1, p.size.Y/2)) }

// Restore goes on from a page whose content this one replaces. items maps the
// former items to those that continue them.
func (p *Page) Restore(previous *Page, items map[base.BlockID]base.BlockID) {
	p.size, p.lastRows, p.waiting = previous.size, previous.lastRows, previous.waiting
	p.opened, p.last, p.passed = items[previous.opened], items[previous.last], items[previous.passed]
	if top, known := previous.top(); known && items[top.item] != 0 {
		p.at = &place{items[top.item], top.row}
	}
}
