package terminal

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
	compactDialogColumns = 68
	dialogColumns        = 92
	dialogRows           = 24
)

// dialogConfig describes a dialog: its title on a quiet frame, the content, and
// the keys below that.
type dialogConfig struct {
	title, description string
	content            scene.Element
	// columns and rows limit the frame. A fitted one is no higher than its
	// content.
	columns, rows int
	fitted        bool
	// hints name the keys of the content, and act runs one that is clicked. The
	// key that leaves the dialog follows them with a word of its own.
	hints func() []keyHint
	act   func(keymap.Action)
	leave string
	// note ends the row of keys with what the content cannot say itself.
	note func() string
	// passing notices go with the next key.
	passing bool
	// closeRequest and dismissed are those of [base.DialogConfig].
	closeRequest, dismissed func()
}

type dialogFrame struct {
	*base.Dialog
	config dialogConfig
	scene  *workspaceScene
	theme  kit.Theme
	panel  *kit.Panel
	// request is the one the dialog was opened from. The dialog takes its place.
	request *decisionSheet
	// parent is the dialog it was opened from. Their edges are in line.
	parent *dialogFrame
	// gap sets the content apart from the title and the keys on a terminal with
	// rows to spare.
	gap    int
	notice notice
}

func (w *workspaceScene) dialog(config dialogConfig) *dialogFrame {
	d := &dialogFrame{config: config, scene: w, theme: w.theme}
	d.panel = kit.NewPanel(kit.PanelConfig{
		Scope: quietFrame(w.theme).Scope(), Frame: kit.Frame{Padding: layout.Symmetric(0, 1)},
		Title: func() string { return " " + statusLineText(d.Title()) + " " },
		Content: scene.NewGroup(scene.GroupConfig{
			Items: []scene.Item{
				{Element: config.content},
				{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { drawNotice(frame.View, d.said()) }})},
				{Element: scene.NewElement(keyHintRow(w.theme, d.keys, d.run))},
			},
			Element: scene.ElementConfig{Measure: layout.MeasureRows(d.height), Preview: d.pass},
			Layout:  d.arrange,
		}).Element(),
	})
	d.Dialog = base.NewDialog(base.DialogConfig{
		Layers: w.Layers, Title: config.title, Description: config.description,
		Content: w.layer(d.panel.Element()), Place: d.place,
		Backdrop:     func(frame scene.Frame) { w.theme.Scrim.Over(frame.View) },
		CloseRequest: config.closeRequest, Dismissed: config.dismissed,
	})
	return d
}

func (d *dialogFrame) Show() bool {
	if !d.Open() {
		d.request, d.parent = d.scene.opener()
		d.scene.frames = append(d.scene.frames, d)
		d.scene.opened()
	}
	return d.Dialog.Show()
}

// tell shows a notice above the keys. An empty one takes the last away.
func (d *dialogFrame) tell(message string) { d.setNotice(newNotice(message)) }

func (d *dialogFrame) warn(message string) { d.setNotice(newWarning(message)) }

func (d *dialogFrame) setNotice(latest notice) {
	d.notice = latest
	d.SetDescription(cmp.Or(latest.message, d.config.description))
	d.Element().Invalidate()
}

func (d *dialogFrame) pass(event scene.Event) scene.EventResult {
	if key, ok := event.Input().(input.Key); ok && key.Down() && d.config.passing && !d.notice.empty() && d.notice.read() {
		d.tell("")
	}
	return event.Result(false)
}

// place leaves a margin of the page around the frame where there is room for
// both.
func (d *dialogFrame) place(space image.Point) image.Rectangle {
	d.gap = rowGap(space.Y)
	columns, rows := d.columns(space), min(d.config.rows, space.Y-2*d.gap)
	if d.config.fitted {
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
func (d *dialogFrame) answers() bool { return d.request != nil && d.request.Open() }

func (d *dialogFrame) columns(space image.Point) int {
	switch {
	case d.answers():
		return d.request.area.Dx()
	case d.parent != nil && d.parent.Open():
		return d.parent.columns(space)
	default:
		return pageColumn(space, d.config.columns).Dx()
	}
}

func (d *dialogFrame) height(width int) int {
	return d.gap + d.config.content.Measure(layout.Down, width) + d.gap + d.noticeRows(width) + 1
}

func (d *dialogFrame) arrange(space scene.Space, _ []scene.Item) []image.Rectangle {
	keys := min(1, max(0, space.Y-2))
	notice := min(d.noticeRows(space.X), max(0, space.Y-keys-1))
	content := space.Y - 2*d.gap - notice - keys
	return []image.Rectangle{
		grid.Area(0, d.gap, space.X, content),
		grid.Area(0, space.Y-keys-notice, space.X, notice),
		grid.Area(0, space.Y-keys, space.X, keys),
	}
}

func (d *dialogFrame) said() reading.Marked { return d.notice.paragraph(d.theme, "", d.theme.Text) }

// noticeRows is the height of the notice and of the gap that sets it apart from
// the keys.
func (d *dialogFrame) noticeRows(width int) int {
	if d.notice.empty() {
		return 0
	}
	return d.said().HeightForWidth(width) + d.gap
}

func (d *dialogFrame) keys(int) ([]keyHint, keyHint) {
	var hints []keyHint
	if d.config.hints != nil {
		hints = d.config.hints()
	}
	hints = append(hints, keyHint{
		key: firstKey(base.DefaultDialogKeys(), base.Close), label: cmp.Or(d.config.leave, "close"), action: base.Close,
	})
	var note keyHint
	if d.config.note != nil {
		note.label = d.config.note()
	}
	return hints, note
}

func (d *dialogFrame) run(action keymap.Action) {
	switch {
	case action != base.Close:
		d.config.act(action)
	case d.config.closeRequest != nil:
		d.config.closeRequest()
	default:
		d.Dismiss()
	}
}
