// Package control has the dialogs, pickers, forms, sheets, and key hints that
// every page of the client is made of. It knows nothing about the product.
package control

import (
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// Stack puts layers above the shell. Each asks the application's keys first from
// inside its own modal, so a key typed before a layer has reached the screen
// cannot act on it.
type Stack struct {
	*base.Layers
	StackConfig
	open []layer
}

// layer is what a dialog opens from and lines up with.
type layer interface {
	Open() bool
	Foreground() bool
}

type StackConfig struct {
	Theme    kit.Theme
	Shortcut func(input.Key) bool
	Observe  func(input.Event)
	// Opened runs when a dialog comes up.
	Opened func()
	// Repeat asks for the key that the user has to press again.
	Repeat func() string
}

func NewStack(config StackConfig) *Stack {
	return &Stack{Layers: base.NewLayers(base.LayersConfig{}), StackConfig: config}
}

// SetContent puts the shell below all dialogs.
func (stack *Stack) SetContent(content scene.Element) { stack.Layers.SetContent(stack.Keyed(content)) }

func (stack *Stack) raise(opening layer) {
	if !opening.Open() {
		stack.open = append(stack.open, opening)
	}
}

// front is the dialog or the sheet that the user is on.
func (stack *Stack) front() layer {
	stack.open = slices.DeleteFunc(stack.open, func(shown layer) bool { return !shown.Open() })
	for _, shown := range stack.open {
		if shown.Foreground() {
			return shown
		}
	}
	return nil
}

// LeaveDialog closes the dialog in front as its own key for that does.
func (stack *Stack) LeaveDialog() bool {
	front, ok := stack.front().(*Dialog)
	if ok {
		front.run(base.Close)
	}
	return ok
}

// DrawRepeat puts the key that is to be pressed again in place of the hints of
// the layer in front, and reports whether there is one.
func (stack *Stack) DrawRepeat(view grid.View, front bool) bool {
	if !front {
		return false
	}
	asked := stack.Repeat()
	DrawHints(view, stack.Theme, []Hint{{Key: asked, Awaits: true}}, Hint{}, HintGap)
	return asked != ""
}

func (stack *Stack) HasModal() bool {
	_, open := stack.Top()
	return open
}

// Keyed asks the application's keys before those of the content.
func (stack *Stack) Keyed(content scene.Element) scene.Element {
	return scene.NewGroup(scene.GroupConfig{
		Overlay: true,
		Items:   []scene.Item{{Element: content}},
		Element: scene.ElementConfig{
			Shortcut: OnKey(stack.Shortcut),
			Preview: func(event scene.Event) scene.EventResult {
				stack.Observe(event.Input())
				return event.Result(false)
			},
		},
	}).Element()
}

// Page opens content that does without the frame of a dialog.
func (stack *Stack) Page(config base.DialogConfig) *base.Dialog {
	config.Layers = stack.Layers
	config.Content = stack.Keyed(config.Content)
	return base.NewDialog(config)
}

// OnKey adapts a handler of typed keys to a scene slot.
func OnKey(handle func(input.Key) bool) func(scene.Event) scene.EventResult {
	return func(event scene.Event) scene.EventResult {
		key, ok := event.Input().(input.Key)
		return event.Result(ok && key.Down() && handle(key))
	}
}
