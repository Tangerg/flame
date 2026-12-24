package terminal

import (
	"context"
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

// approvalChoices keeps the chosen verdict in view at any height. The lasting
// ones on offer share a scope.
type approvalChoices struct {
	*base.List[approvalAction]
	approval *conversation.Approval
	scope    int
	group    *scene.Group
	rows     int
	edited   bool
}

func newApprovalChoices(a *approvalPane, approval *conversation.Approval, initial approvalAction, scope protocol.ApprovalRuleScope) *approvalChoices {
	c := &approvalChoices{approval: approval, rows: compactApprovalRows, edited: a.edited}
	c.scope = max(0, slices.IndexFunc(approval.Remember, func(choice protocol.RememberChoice) bool { return choice.Scope == scope }))
	options := approvalOptions(approval, c.scope)
	keys := reviewListKeys(base.DefaultListKeys())
	// Enter answers the request, wherever its verdict has scrolled to.
	keys.Rebind(base.Activate)
	c.List = base.NewList(base.ListConfig[approvalAction]{RowsConfig: base.RowsConfig[approvalAction]{
		Items: options, Keys: keys,
		Row: func(view base.RowView, row base.Row[approvalAction]) {
			style, mark := view.Band(row.Selected), a.theme.Glyphs.Free
			if row.Selected {
				mark = a.theme.Glyphs.Taken
			}
			verdict, scope := row.Item.label(false)
			reach := style
			if row.Selected && row.Item.remember == protocol.ApprovalRuleScopeGlobal {
				reach.FG = a.theme.Warning.FG
			}
			line := append(text.Of(mark+" "+numberedLabel(row.At, verdict), style), text.Of(scope, reach)...)
			if row.Selected && c.switchable(row.Item) {
				line = append(line, scopeHint(a.theme, view, line.Width(), style)...)
			}
			kit.Split{Start: line, Ellipsis: a.theme.Glyphs.Ellipsis}.Draw(view.View)
		},
		Act: func(_ context.Context, _ approvalAction, action keymap.Action) (scene.ActionState, error) {
			if action != switchApprovalScope {
				return scene.Unchanged, scene.ErrUnavailable
			}
			c.setScope((c.scope + 1) % len(approval.Remember))
			return scene.Applied, nil
		},
	}})
	c.Select(slices.Index(options, initial))
	c.group = scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(func(int) int { return c.rows }),
			Semantics: func() scene.Semantic {
				verdict, scope := c.action().label(false)
				return scene.Semantic{Role: scene.RoleGroup, Name: "Decision", Value: verdict + scope}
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
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			return []image.Rectangle{grid.Area(0, 0, space.X, max(space.Y-c.hintRows(), min(space.Y, 1)))}
		},
	})
	return c
}

// scopeHint names the keys that switch the scope beside a verdict of the given
// width, and takes a click for them.
func scopeHint(theme kit.Theme, view base.RowView, used int, style grid.Style) text.Line {
	const hint = "←/→ scope"
	width, _ := view.Size()
	at := used + approvalColumnGap
	if at+text.Width(hint) > width {
		return nil
	}
	color := theme.Muted
	if view.Target(grid.Area(at, 0, text.Width(hint), 1), switchApprovalScope).Hovered() {
		color = theme.Accent
	}
	return append(text.Of(strings.Repeat(" ", approvalColumnGap), style), text.Of(hint, style.Merge(color))...)
}

// action is the verdict in force. Either decision can always be made once.
func (c *approvalChoices) action() approvalAction {
	chosen, _ := c.Current()
	return chosen
}

func (c *approvalChoices) choose(action approvalAction) {
	for i := range c.Len() {
		if option, _ := c.At(i); option == action {
			c.Select(i)
			return
		}
	}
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

func (c *approvalChoices) Element() scene.Element { return c.group.Element() }
