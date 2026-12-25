package terminal

import (
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// modal is a dialog of any look.
type modal interface {
	Show() bool
	Open() bool
	Foreground() bool
	Dismiss() bool
}

// workspaceScene stacks dialogs above the shell. Each layer asks the
// application's keys first from inside its own modal, so a key typed before
// a layer has reached the screen cannot act on it.
type workspaceScene struct {
	*base.Layers
	theme kit.Theme
	// request is the sheet that was sized last. A page can cover it.
	request *decisionSheet
	// frames are the dialogs on the screen.
	frames   []*dialogFrame
	shortcut func(input.Key) bool
	observe  func(input.Event)
	// opened runs when a dialog comes up.
	opened func()
}

func newWorkspaceScene(theme kit.Theme, shortcut func(input.Key) bool, observe func(input.Event), opened func()) *workspaceScene {
	return &workspaceScene{Layers: base.NewLayers(base.LayersConfig{}), theme: theme, shortcut: shortcut, observe: observe, opened: opened}
}

// opener finds what a new dialog is opened from.
func (w *workspaceScene) opener() (request *decisionSheet, parent *dialogFrame) {
	w.frames = slices.DeleteFunc(w.frames, func(frame *dialogFrame) bool { return !frame.Open() })
	for _, frame := range w.frames {
		if frame.Foreground() {
			return frame.request, frame
		}
	}
	if w.request != nil && w.request.Foreground() {
		request = w.request
	}
	return request, nil
}

// leaveDialog closes the dialog in front as its own key for that does.
func (w *workspaceScene) leaveDialog() bool {
	_, front := w.opener()
	if front == nil {
		return false
	}
	front.run(base.Close)
	return true
}

func (w *workspaceScene) hasModal() bool {
	_, open := w.Top()
	return open
}

func (w *workspaceScene) layer(content scene.Element) scene.Element {
	return scene.NewGroup(scene.GroupConfig{
		Overlay: true,
		Items:   []scene.Item{{Element: content}},
		Element: scene.ElementConfig{
			Shortcut: onKey(w.shortcut),
			Preview: func(event scene.Event) scene.EventResult {
				w.observe(event.Input())
				return event.Result(false)
			},
		},
	}).Element()
}

// page covers the shell with content that has no frame of its own.
func (w *workspaceScene) page(config base.DialogConfig) *base.Dialog {
	config.Layers = w.Layers
	config.Content = w.layer(config.Content)
	return base.NewDialog(config)
}

// onKey adapts a handler of typed keys to a scene slot.
func onKey(handle func(input.Key) bool) func(scene.Event) scene.EventResult {
	return func(event scene.Event) scene.EventResult {
		key, ok := event.Input().(input.Key)
		return event.Result(ok && key.Down() && handle(key))
	}
}
