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
	config.Behavior.Preview = w.preview
	config.Behavior.Layers = &w.Layers
	return kit.NewDialog(config).Controller()
}
