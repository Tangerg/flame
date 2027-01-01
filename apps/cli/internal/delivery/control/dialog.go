package control

import (
	"cmp"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	CompactDialogColumns = 68
	DialogColumns        = 92
	dialogRows           = 24
)

// DialogConfig describes a dialog: its title on a quiet frame, the content, and
// the keys below that.
type DialogConfig struct {
	Title, Description string
	Content            scene.Element
	// Columns limit the frame, which is no higher than its content unless its
	// height is steady.
	Columns int
	Steady  bool
	// Hints name the keys of the content, and act runs one that is clicked. The
	// key that leaves the dialog follows them with a word of its own.
	Hints func() []Hint
	Act   func(keymap.Action)
	Leave string
	// Note ends the row of keys with what the content cannot say itself.
	Note func() string
	// Passing notices go with the next key.
	Passing bool
	// CloseRequest and Dismissed are those of [base.DialogConfig].
	CloseRequest, Dismissed func()
}

type Dialog struct {
	*base.Dialog
	config DialogConfig
	stack  *Stack
	panel  *kit.Panel
	// request is the one the dialog was opened from. The dialog takes its place.
	request *Sheet
	// parent is the dialog it was opened from. Their edges are in line.
	parent *Dialog
	// gap sets the content apart from the title and the keys on a terminal with
	// rows to spare.
	gap    int
	notice Notice
}

func (stack *Stack) Dialog(config DialogConfig) *Dialog {
	config.Columns = cmp.Or(config.Columns, DialogColumns)
	d := &Dialog{config: config, stack: stack}
	d.panel = kit.NewPanel(kit.PanelConfig{
		Scope: QuietFrame(stack.Theme).Scope(), Frame: kit.Frame{Padding: layout.Symmetric(0, 1)},
		Title: func() string { return " " + reading.OneLine(d.Title()) + " " },
		Content: scene.NewGroup(scene.GroupConfig{
			Items: []scene.Item{
				{Element: config.Content},
				{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { DrawNotice(frame.View, d.said()) }})},
				{Element: scene.NewElement(stack.HintRow(func() bool { return d.Foreground() }, d.keys, d.run))},
			},
			Element: scene.ElementConfig{Measure: layout.MeasureRows(d.height), Preview: d.pass},
			Layout:  d.arrange,
		}).Element(),
	})
	d.Dialog = stack.Page(base.DialogConfig{
		Title: config.Title, Description: config.Description, Content: d.panel.Element(), Place: d.place,
		Backdrop:     func(frame scene.Frame) { stack.Theme.Scrim.Over(frame.View) },
		CloseRequest: config.CloseRequest, Dismissed: config.Dismissed,
	})
	return d
}

func (d *Dialog) Show() bool {
	if !d.Open() {
		d.request, d.parent = nil, nil
		switch front := d.stack.front().(type) {
		case *Dialog:
			d.request, d.parent = front.request, front
		case *Sheet:
			d.request = front
		}
		d.stack.raise(d)
		d.stack.Opened()
	}
	return d.Dialog.Show()
}

// Tell shows a notice above the keys. An empty one takes the last away.
func (d *Dialog) Tell(message string) { d.Say(NewNotice(message)) }

func (d *Dialog) Warn(message string) { d.Say(NewWarning(message)) }

func (d *Dialog) Say(latest Notice) {
	d.notice = latest
	d.SetDescription(cmp.Or(latest.message, d.config.Description))
	d.Element().Invalidate()
}

func (d *Dialog) pass(event scene.Event) scene.EventResult {
	if key, ok := event.Input().(input.Key); ok && key.Down() && d.config.Passing && !d.notice.Empty() && d.notice.Read() {
		d.Tell("")
	}
	return event.Result(false)
}

// place leaves a margin of the page around the frame where there is room for
// both.
func (d *Dialog) place(space image.Point) image.Rectangle {
	d.gap = RowGap(space.Y)
	columns, rows := d.columns(space), min(dialogRows, space.Y-2*d.gap)
	if !d.config.Steady {
		rows = min(rows, d.panel.HeightForWidth(columns))
	}
	if d.answers() {
		area := d.request.area.Union(d.request.hints)
		area.Min.Y = max(min(area.Min.Y, area.Max.Y-rows), 0)
		return area
	}
	return layout.Placement{Width: columns, Height: max(rows, 1)}.In(space)
}

// answers reports whether the request that the dialog was opened from is still
// there.
func (d *Dialog) answers() bool { return d.request != nil && d.request.Open() }

func (d *Dialog) columns(space image.Point) int {
	switch {
	case d.answers():
		return d.request.area.Dx()
	case d.parent != nil && d.parent.Open():
		return d.parent.columns(space)
	default:
		return PageColumn(space, d.config.Columns).Dx()
	}
}

func (d *Dialog) height(width int) int {
	return d.gap + d.config.Content.Measure(layout.Down, width) + d.gap + d.noticeRows(width) + 1
}

func (d *Dialog) arrange(space scene.Space, _ []scene.Item) []image.Rectangle {
	keys := min(1, max(0, space.Y-2))
	notice := min(d.noticeRows(space.X), max(0, space.Y-keys-1))
	content := space.Y - 2*d.gap - notice - keys
	return []image.Rectangle{
		grid.Area(0, d.gap, space.X, content),
		grid.Area(0, space.Y-keys-notice, space.X, notice),
		grid.Area(0, space.Y-keys, space.X, keys),
	}
}

func (d *Dialog) said() reading.Marked {
	return d.notice.Paragraph(d.stack.Theme, "", d.stack.Theme.Text)
}

// noticeRows is the height of the notice and of the gap that sets it apart from
// the keys.
func (d *Dialog) noticeRows(width int) int {
	if d.notice.Empty() {
		return 0
	}
	return d.said().HeightForWidth(width) + d.gap
}

func (d *Dialog) keys(int) ([]Hint, Hint) {
	var hints []Hint
	if d.config.Hints != nil {
		hints = d.config.Hints()
	}
	hints = append(hints, Hint{
		Key: FirstKey(base.DefaultDialogKeys(), base.Close), Label: cmp.Or(d.config.Leave, "close"), Action: base.Close,
	})
	var note Hint
	if d.config.Note != nil {
		note.Label = d.config.Note()
	}
	return hints, note
}

func (d *Dialog) run(action keymap.Action) {
	switch {
	case action != base.Close:
		d.config.Act(action)
	case d.config.CloseRequest != nil:
		d.config.CloseRequest()
	default:
		d.Dismiss()
	}
}
