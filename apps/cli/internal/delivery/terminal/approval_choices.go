package terminal

import (
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// An approval must reveal the current decision on resize without making the
// wheel select a different permission. Select does not expose its scroll,
// and List's FollowSelection would change the decision on wheel input.
type approvalChoices struct {
	*base.List[base.Option[approvalAction]]
	group    *scene.Group
	label    string
	rows     int
	revision uint64
	checked  *byte
}

func newApprovalChoices(a *approvalPane, approval *conversation.Approval, initial approvalAction) *approvalChoices {
	c := &approvalChoices{label: "←/→ scope", rows: approvalChoiceRows + 1}
	if approval != nil && len(approval.EditablePaths) > 0 {
		c.label = "e edit arguments · " + c.label
	}
	if a.edited {
		c.label = "ctrl+r restore original · " + c.label
	}
	options := numberedOptions(approvalOptions(approval))
	c.List = base.NewList(base.ListConfig[base.Option[approvalAction]]{
		Items: options, Keys: reviewListKeys(base.DefaultListKeys()),
		Row: func(v grid.View, _ int, option base.Option[approvalAction], selected bool) {
			style, mark := a.theme.Text, a.glyphs.Free
			if selected {
				style, mark = a.theme.Selection, a.glyphs.Taken
				v.Fill(v.Bounds(), style)
			}
			kit.Label{Text: mark + " " + option.Label, Style: style, Ellipsis: a.glyphs.Ellipsis}.Draw(v)
		},
	})
	for i, option := range options {
		if option.Value == initial {
			c.Select(i)
			break
		}
	}
	c.Subscribe(func() {
		c.revision++
		c.checked = nil
	})
	c.group = scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(func(int) int { return c.rows }),
			Semantics: func() scene.Semantic {
				selected, _ := c.Current()
				return scene.Semantic{Role: scene.RoleGroup, Name: c.label, Value: selected.Label}
			},
			Paint: func(frame scene.Frame) {
				if width, height := frame.Size(); height > 1 {
					text.Of(c.label, a.theme.Strong).Truncate(width, a.glyphs.Ellipsis).Draw(frame.View, 0, 0)
				}
			},
		},
		Items: []scene.Item{{Element: c.List.Element()}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			top := min(1, max(0, space.Y-1))
			return []image.Rectangle{grid.Area(0, top, space.X, space.Y-top)}
		},
	})
	return c
}

func (c *approvalChoices) fit(rows int) {
	rows = max(1, min(rows, approvalChoiceRows+1))
	if c.rows != rows {
		c.rows = rows
		c.Scroll().Reveal(c.Selected(), c.Selected())
		c.Element().Invalidate()
	}
}

func (c *approvalChoices) chooseNumber(index int) {
	if index >= c.Len() {
		return
	}
	if index == c.Selected() {
		// The user may have scrolled the selected row out of sight.
		c.Scroll().Reveal(index, index)
		return
	}
	c.Select(index)
}

func (c *approvalChoices) Element() scene.Element { return c.group.Element() }
func (c *approvalChoices) Label() string          { return c.label }
func (c *approvalChoices) Revision() uint64       { return c.revision }

// The list always includes Allow once and Deny once. Every selection is
// valid, but a later check or change still revokes the form's receipt.
func (c *approvalChoices) Error() error { return nil }

func (c *approvalChoices) Validate() error {
	c.checked = new(byte)
	return nil
}

func (c *approvalChoices) Validation() func() bool {
	if c.checked == nil {
		return nil
	}
	checked := c.checked
	return func() bool { return c.checked == checked }
}
