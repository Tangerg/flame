package control

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

type PickerDialog[T any] struct {
	Picker *Picker[T]
	Dialog *Dialog
}

type PickerDialogConfig[T any] struct {
	PickerConfig[T]
	Stack *Stack
	Title string
	// Columns is the width of the frame, unless the usual one will do.
	Columns int
	// Verb says what choosing does.
	Verb func(T) string
	// Stays keeps the dialog until the choice has something to show in its
	// place, and steady its height while its choices change.
	Stays, Steady bool
	// Hints name the keys that run do before the search field reads them.
	Hints     func() []Hint
	Keys      *keymap.Map
	Do        func(keymap.Action) bool
	Dismissed func()
}

func NewPickerDialog[T any](config PickerDialogConfig[T]) *PickerDialog[T] {
	d := &PickerDialog[T]{}
	choose := config.Choose
	config.Choose = func(item T) {
		if !d.Dialog.Open() {
			return
		}
		if !config.Stays {
			d.Dialog.Dismiss()
		}
		choose(item)
	}
	d.Picker = NewPicker(config.Stack.Theme, config.PickerConfig)
	content := d.Picker.Element()
	if config.Keys != nil {
		content = base.NewShortcuts(base.ShortcutsConfig{Content: content, Keys: config.Keys, Do: config.Do, First: true}).Element()
	}
	d.Dialog = config.Stack.Dialog(DialogConfig{
		Title: config.Title, Content: content, Columns: config.Columns, Steady: config.Steady || config.Source != nil,
		Hints: func() []Hint {
			hints := d.Picker.Hints(config.Verb)
			if config.Hints != nil {
				hints = append(hints, config.Hints()...)
			}
			return hints
		},
		Act: func(action keymap.Action) {
			if !d.Picker.Activate(action) {
				config.Do(action)
			}
		},
		Note: d.Picker.position, Passing: true, Dismissed: config.Dismissed,
	})
	return d
}

// Hints name the key that chooses, while there is a choice.
func (p *Picker[T]) Hints(verb func(T) string) []Hint {
	item, ok := p.Visible()
	if !ok {
		return nil
	}
	return []Hint{{Key: FirstKey(PickerKeys(), base.Activate), Label: verb(item), Action: base.Activate}}
}

// Activate chooses what the screen shows as current.
func (p *Picker[T]) Activate(action keymap.Action) bool {
	if action != base.Activate {
		return false
	}
	if _, shown := p.List().PresentedCurrent(); shown {
		p.List().Do(action)
	}
	return true
}

// Always is the verb of choices that all do the same.
func Always[T any](verb string) func(T) string { return func(T) string { return verb } }

func (d *PickerDialog[T]) Show(items []T) {
	d.Picker.List().SetItems(items)
	d.Search()
}

// Refresh repeats the search of an open dialog, whose source knows more by now.
func (d *PickerDialog[T]) Refresh() {
	if d.Dialog.Open() {
		d.Picker.Refresh()
	}
}

// Search opens a dialog whose source finds the items.
func (d *PickerDialog[T]) Search() {
	d.Picker.Reset()
	d.Dialog.Tell("")
	d.Dialog.Show()
}
