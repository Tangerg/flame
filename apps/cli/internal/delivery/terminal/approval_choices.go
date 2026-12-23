package terminal

import (
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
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
	edited   bool
	revision uint64
	checked  *byte
}

func newApprovalChoices(a *approvalPane, approval *conversation.Approval, initial approvalAction) *approvalChoices {
	c := &approvalChoices{label: "Decision", rows: compactApprovalChoices + 1, edited: a.edited}
	options := numberedOptions(approvalOptions(approval))
	c.List = base.NewList(base.ListConfig[base.Option[approvalAction]]{
		Items: options, Keys: reviewListKeys(base.DefaultListKeys()),
		Row: func(v grid.View, _ int, option base.Option[approvalAction], selected bool) {
			style, mark := a.theme.Text, a.glyphs.Free
			if selected {
				style, mark = a.theme.Selection, a.glyphs.Taken
				v.Fill(v.Bounds(), style)
			}
			line := text.Of(mark+" "+option.Label, style)
			if selected && option.Value.remember == protocol.ApprovalRuleScopeGlobal {
				style.FG = a.theme.Warning.FG
				line = append(line, text.Of("  Matches across workspaces", style)...)
			}
			kit.Split{Start: line, Ellipsis: a.glyphs.Ellipsis}.Draw(v)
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
				width, height := frame.Size()
				if c.hintRows() == 0 || height < 2 {
					return
				}
				hints := kit.Hints{Theme: hintTheme(a.theme)}
				if c.edited {
					hints.Add("ctrl+r", "restore original")
				}
				if approval != nil && len(approval.EditablePaths) > 0 {
					hints.Add("e", "edit arguments")
				}
				hints.Add("←/→", "scope")
				hints.Draw(frame.View.Sub(grid.Area(0, height-1, width, 1)))
			},
		},
		Items: []scene.Item{{Element: c.List.Element()}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			return []image.Rectangle{grid.Area(0, 0, space.X, max(space.Y-c.hintRows(), min(space.Y, 1)))}
		},
	})
	return c
}

func (c *approvalChoices) fit(options int) {
	options = max(0, min(options, c.Len()))
	rows := max(1, options)
	if options > 0 && (options < c.Len() || c.edited) {
		rows++
	}
	if c.rows != rows {
		c.rows = rows
		c.Scroll().Reveal(c.Selected(), c.Selected())
		c.Element().Invalidate()
	}
}

// complete reports whether every option is on screen at once. The list then
// needs no hint for reaching the others.
func (c *approvalChoices) complete() bool { return c.rows >= c.Len() }

func (c *approvalChoices) shows(index int) bool {
	top := c.Scroll().Offset()
	return index >= top && index < top+c.rows-c.hintRows()
}

func (c *approvalChoices) hintRows() int {
	if c.rows > 1 && (c.edited || !c.complete()) {
		return 1
	}
	return 0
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
