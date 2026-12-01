package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type workspaceScene struct {
	base.Layers
	preview func(scene.Event) scene.EventResult
}

func (w *workspaceScene) hasModal() bool {
	_, open := w.Top()
	return open
}
