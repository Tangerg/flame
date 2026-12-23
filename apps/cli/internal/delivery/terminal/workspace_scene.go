package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type workspaceScene struct {
	base.Layers
	preview func(scene.Event) scene.EventResult
}

func (w *workspaceScene) hasModal() bool {
	_, open := w.Top()
	return open
}

func (w *workspaceScene) dialog(config kit.DialogConfig) *base.Dialog {
	return w.mount(config).Controller()
}

func (w *workspaceScene) mount(config kit.DialogConfig) *kit.Dialog {
	if preview := config.Behavior.Preview; preview != nil {
		config.Behavior.Preview = func(event scene.Event) scene.EventResult {
			if result := w.preview(event); result.Consumed {
				return result
			}
			return preview(event)
		}
	} else {
		config.Behavior.Preview = w.preview
	}
	config.Behavior.Layers = &w.Layers
	return kit.NewDialog(config)
}
