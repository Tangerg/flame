package terminal

import (
	"cmp"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

type pickerDialog[T any] struct {
	picker *picker[T]
	dialog *dialogFrame
}

type pickerDialogConfig[T any] struct {
	pickerConfig[T]
	stack *workspaceScene
	title string
	// columns is the width of the frame, unless the usual one will do.
	columns int
	// verb says what choosing does.
	verb func(T) string
	// stays keeps the dialog until the choice has something to show in its
	// place, and steady its height while its choices change.
	stays, steady bool
	// hints name the keys that run do before the search field reads them.
	hints     func() []keyHint
	keys      *keymap.Map
	do        func(keymap.Action) bool
	dismissed func()
}

func newPickerDialog[T any](config pickerDialogConfig[T]) *pickerDialog[T] {
	d := &pickerDialog[T]{}
	choose := config.choose
	config.choose = func(item T) {
		if !d.dialog.Open() {
			return
		}
		if !config.stays {
			d.dialog.Dismiss()
		}
		choose(item)
	}
	d.picker = newPicker(config.stack.theme, config.pickerConfig)
	content := d.picker.Element()
	if config.keys != nil {
		content = base.NewShortcuts(base.ShortcutsConfig{Content: content, Keys: config.keys, Do: config.do, First: true}).Element()
	}
	d.dialog = config.stack.dialog(dialogConfig{
		title: config.title, content: content, columns: cmp.Or(config.columns, dialogColumns), rows: dialogRows, fitted: config.source == nil && !config.steady,
		hints: func() []keyHint {
			hints := d.picker.hints(config.verb)
			if config.hints != nil {
				hints = append(hints, config.hints()...)
			}
			return hints
		},
		act: func(action keymap.Action) {
			if !d.picker.activate(action) {
				config.do(action)
			}
		},
		note: d.picker.position, passing: true, dismissed: config.dismissed,
	})
	return d
}

// hints name the key that chooses, while there is a choice.
func (p *picker[T]) hints(verb func(T) string) []keyHint {
	item, ok := p.List().Current()
	if !ok {
		return nil
	}
	return []keyHint{{key: firstKey(pickerKeys(), base.Activate), label: verb(item), action: base.Activate}}
}

// activate chooses what the screen shows as current.
func (p *picker[T]) activate(action keymap.Action) bool {
	if action != base.Activate {
		return false
	}
	if _, shown := p.List().PresentedCurrent(); shown {
		p.List().Do(action)
	}
	return true
}

// always is the verb of choices that all do the same.
func always[T any](verb string) func(T) string { return func(T) string { return verb } }

func (d *pickerDialog[T]) show(items []T) {
	d.picker.List().SetItems(items)
	d.search()
}

// refresh repeats the search of an open dialog, whose source knows more by now.
func (d *pickerDialog[T]) refresh() {
	if d.dialog.Open() {
		d.picker.Refresh()
	}
}

// search opens a dialog whose source finds the items.
func (d *pickerDialog[T]) search() {
	d.picker.Reset()
	d.dialog.tell("")
	d.dialog.Show()
}
