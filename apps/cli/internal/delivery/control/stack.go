// Package control has the dialogs, pickers, forms, sheets, and key hints that
// every page of the client is made of. It knows nothing about the product.
package control

import (
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// Stack puts dialogs above the shell. Each layer asks the
// application's keys first from inside its own modal, so a key typed before
// a layer has reached the screen cannot act on it.
type Stack struct {
	*base.Layers
	StackConfig
	// request is the sheet that was sized last. A page can cover it.
	request *Sheet
	// frames are the dialogs on the screen.
	frames []*Dialog
}

type StackConfig struct {
	Theme    kit.Theme
	Shortcut func(input.Key) bool
	Observe  func(input.Event)
	// Opened runs when a dialog comes up.
	Opened func()
}

func NewStack(config StackConfig) *Stack {
	return &Stack{Layers: base.NewLayers(base.LayersConfig{}), StackConfig: config}
}

// SetContent puts the shell below all dialogs.
func (stack *Stack) SetContent(content scene.Element) { stack.Layers.SetContent(stack.Layer(content)) }

// opener finds what a new dialog is opened from.
func (stack *Stack) opener() (request *Sheet, parent *Dialog) {
	stack.frames = slices.DeleteFunc(stack.frames, func(frame *Dialog) bool { return !frame.Open() })
	for _, frame := range stack.frames {
		if frame.Foreground() {
			return frame.request, frame
		}
	}
	if stack.request != nil && stack.request.Foreground() {
		request = stack.request
	}
	return request, nil
}

// LeaveDialog closes the dialog in front as its own key for that does.
func (stack *Stack) LeaveDialog() bool {
	_, front := stack.opener()
	if front == nil {
		return false
	}
	front.run(base.Close)
	return true
}

func (stack *Stack) HasModal() bool {
	_, open := stack.Top()
	return open
}

func (stack *Stack) Layer(content scene.Element) scene.Element {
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
	config.Content = stack.Layer(config.Content)
	return base.NewDialog(config)
}

// OnKey adapts a handler of typed keys to a scene slot.
func OnKey(handle func(input.Key) bool) func(scene.Event) scene.EventResult {
	return func(event scene.Event) scene.EventResult {
		key, ok := event.Input().(input.Key)
		return event.Result(ok && key.Down() && handle(key))
	}
}
