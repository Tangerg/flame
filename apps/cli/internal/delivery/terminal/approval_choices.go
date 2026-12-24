package terminal

import (
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const switchApprovalScope keymap.Action = "switch-scope"

// An approval must reveal the current decision on resize without making the
// wheel select a different permission. Select does not expose its scroll,
// and List's FollowSelection would change the decision on wheel input.
type approvalChoices struct {
	*base.List[approvalAction]
	approval *conversation.Approval
	scope    int
	group    *scene.Group
	label    string
	rows     int
	edited   bool
	revision uint64
	checked  *byte
}

func newApprovalChoices(a *approvalPane, approval *conversation.Approval, initial approvalAction, scope protocol.ApprovalRuleScope) *approvalChoices {
	c := &approvalChoices{approval: approval, label: "Decision", rows: compactApprovalRows, edited: a.edited}
	c.scope = max(0, slices.IndexFunc(approval.Remember, func(choice protocol.RememberChoice) bool { return choice.Scope == scope }))
	options := approvalOptions(approval, c.scope)
	c.List = base.NewList(base.ListConfig[approvalAction]{
		Items: options, Keys: reviewListKeys(base.DefaultListKeys()),
		InteractiveRow: func(v grid.View, index int, option approvalAction, state base.RowState) []base.RowTarget {
			style, mark := a.theme.Text, a.glyphs.Free
			if state.Selected {
				style, mark = a.theme.Selection, a.glyphs.Taken
				v.Fill(v.Bounds(), style)
			}
			verdict, scope := option.label(false)
			reach := style
			if state.Selected && option.remember == protocol.ApprovalRuleScopeGlobal {
				reach.FG = a.theme.Warning.FG
			}
			row := append(text.Of(mark+" "+numberedLabel(index, verdict), style), text.Of(scope, reach)...)
			var targets []base.RowTarget
			if width, _ := v.Size(); state.Selected && c.switchable(option) {
				hint := style.Merge(a.theme.Muted)
				if state.HoverAction == switchApprovalScope {
					hint = style.Merge(a.theme.Accent)
				}
				keys := text.Of("←/→ scope", hint)
				if at := row.Width() + approvalColumnGap; at+keys.Width() <= width {
					row = slices.Concat(row, text.Of(strings.Repeat(" ", approvalColumnGap), style), keys)
					targets = []base.RowTarget{{Area: grid.Area(at, 0, keys.Width(), 1), Action: switchApprovalScope}}
				}
			}
			kit.Split{Start: row, Ellipsis: a.glyphs.Ellipsis}.Draw(v)
			return targets
		},
		Action: func(int, approvalAction, keymap.Action) {
			c.setScope((c.scope + 1) % len(approval.Remember))
		},
	})
	if index := slices.Index(options, initial); index >= 0 {
		c.Select(index)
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
				verdict, scope := selected.label(false)
				return scene.Semantic{Role: scene.RoleGroup, Name: c.label, Value: verdict + scope}
			},
			Paint: func(frame scene.Frame) {
				width, height := frame.Size()
				if c.hintRows() == 0 || height < 2 {
					return
				}
				hints := kit.Hints{Theme: hintTheme(a.theme)}
				hints.Add("ctrl+r", "restore original")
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

// size counts every option and, for an edited request, the keys below them.
func (c *approvalChoices) size() int {
	if c.edited {
		return c.Len() + 1
	}
	return c.Len()
}

func (c *approvalChoices) fit(rows int) {
	if rows = min(max(rows, 1), c.size()); c.rows != rows {
		c.rows = rows
		c.Scroll().Reveal(c.Selected(), c.Selected())
		c.Element().Invalidate()
	}
}

func (c *approvalChoices) hintRows() int {
	if c.edited && c.rows > 1 {
		return 1
	}
	return 0
}

// shows answers for the frame being drawn, which may be the first one after a
// resize.
func (c *approvalChoices) shows(index int) bool {
	window := c.rows - c.hintRows()
	top := c.Scroll().Resolve(c.Len(), window)
	return index >= top && index < top+window
}

func (c *approvalChoices) switchable(option approvalAction) bool {
	return option.remember != "" && len(c.approval.Remember) > 1
}

func (c *approvalChoices) setScope(index int) {
	index = min(max(index, 0), len(c.approval.Remember)-1)
	if index != c.scope {
		c.scope = index
		c.SetItems(approvalOptions(c.approval, index))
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
