package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// workspaceScene stacks dialogs above the shell. Each layer asks the
// application's keys first from inside its own modal, so a key typed before
// a layer has reached the screen cannot act on it.
type workspaceScene struct {
	*base.Layers
	shortcut func(input.Key) bool
	observe  func(input.Event)
}

func newWorkspaceScene(shortcut func(input.Key) bool, observe func(input.Event)) *workspaceScene {
	return &workspaceScene{Layers: base.NewLayers(base.LayersConfig{}), shortcut: shortcut, observe: observe}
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

func (w *workspaceScene) dialog(config kit.DialogConfig) *base.Dialog {
	config.Behavior.Layers = w.Layers
	config.Behavior.Content = w.layer(config.Behavior.Content)
	return kit.NewDialog(config).Controller()
}

// onKey adapts a handler of typed keys to a scene slot.
func onKey(handle func(input.Key) bool) func(scene.Event) scene.EventResult {
	return func(event scene.Event) scene.EventResult {
		key, ok := event.Input().(input.Key)
		return event.Result(ok && key.Down() && handle(key))
	}
}
