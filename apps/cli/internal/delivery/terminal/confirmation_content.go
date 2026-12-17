package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const confirmationFormMaxRows = 7

type confirmationContentPane struct {
	viewport *base.Viewport
	form     *kit.Form
	group    *scene.Group
}

func (p *confirmationContentPane) Element() scene.Element {
	if p.group == nil {
		p.viewport.Element().SetFocusable(func() bool { return false })
		const gap = 1
		p.group = scene.NewGroup(scene.GroupConfig{
			Axis: layout.Down,
			Gap:  gap,
			Items: []scene.Item{
				{Element: p.viewport.Element(), Size: layout.Flex(1)},
				{Element: p.form.Element(), Size: layout.Measured(0, confirmationFormMaxRows)},
			},
			Element: scene.ElementConfig{
				Measure: layout.MeasureRows(func(width int) int {
					return p.viewport.HeightForWidth(width) + gap + min(p.form.HeightForWidth(width), confirmationFormMaxRows)
				}),
				Preview: func(event scene.Event) scene.EventResult {
					key, ok := event.Input().(input.Key)
					if !ok || !key.Down() {
						return scene.EventResult{}
					}
					switch {
					case key.Is(input.PageUp, 0):
						return scene.EventResult{Consumed: p.viewport.Do(base.ScrollPageUp)}
					case key.Is(input.PageDown, 0):
						return scene.EventResult{Consumed: p.viewport.Do(base.ScrollPageDown)}
					}
					return scene.EventResult{}
				},
			},
		})
	}
	return p.group.Element()
}
