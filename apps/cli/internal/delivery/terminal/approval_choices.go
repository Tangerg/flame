package terminal

import (
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// approvalChoices are the verdicts on offer. The lasting ones share a scope,
// and feedback goes with a denial.
type approvalChoices struct {
	*base.List[approvalAction]
	rows     *control.Choices
	approval *conversation.Approval
	edited   bool
	scope    int
}

func newApprovalChoices(
	a *approvalPane, approval *conversation.Approval, initial approvalAction, scope protocol.ApprovalRuleScope, feedback *base.Editor,
) *approvalChoices {
	c, theme := &approvalChoices{approval: approval, edited: a.edited}, a.theme
	c.scope = max(0, slices.IndexFunc(approval.Remember, func(choice protocol.RememberChoice) bool { return choice.Scope == scope }))
	options := approvalOptions(approval, c.scope)
	keys := base.DefaultListKeys()
	// Enter answers the request, wherever its verdict has scrolled to.
	keys.Rebind(base.Activate)
	c.List = base.NewList(base.ListConfig[approvalAction]{RowsConfig: base.RowsConfig[approvalAction]{
		Items: options, Keys: keys, Look: theme,
		Row: func(view base.RowView, row base.Row[approvalAction]) {
			width, _ := view.Size()
			view = c.rows.LabelView(view, row.At)
			style, mark := view.Band(row.Selected), theme.Glyphs.Free
			if row.Selected {
				mark = theme.Glyphs.Taken
			}
			verdict, scope := c.caption(row.At, width, mark)
			reach := style
			if row.Selected && row.Item.remember == protocol.ApprovalRuleScopeGlobal {
				reach.FG = theme.Warning.FG
			}
			line := append(text.Of(verdict, style), text.Of(scope, reach)...)
			kit.Split{Start: line, Ellipsis: theme.Glyphs.Ellipsis}.Draw(view.View)
		},
	}})
	c.Select(slices.Index(options, initial))
	c.rows = &control.Choices{Options: c.List, Words: feedback, WordsRow: c.feedbackRow, Label: func(row, _ int) int {
		option, _ := c.At(row)
		verdict, scope := option.label(c.edited)
		return text.Width(theme.Glyphs.Taken + " " + numberedLabel(row, verdict) + scope)
	}}
	c.rows.Mount(theme)
	return c
}

// caption keeps the numbers aligned across the choices. Once the full
// labels no longer fit, the selected scope moves to the frame.
func (c *approvalChoices) caption(row, width int, mark string) (verdict, scope string) {
	item, _ := c.At(row)
	verdict, scope = item.label(c.edited)
	prefix := mark + " " + numberedLabel(row, "")
	whole, numbered := true, true
	for _, option := range c.Items() {
		label, span := option.label(c.edited)
		whole = whole && text.Width(prefix+label+span) <= width
		if option.decision != "" {
			numbered = numbered && text.Width(prefix+label) <= width
		}
	}
	if column, shown := c.rows.WordsColumn(row, width); shown {
		width = column - 1
	}
	if whole && text.Width(prefix+verdict+scope) <= width {
		return prefix + verdict, scope
	}
	if !numbered || text.Width(prefix+item.verb(false)) > width && item.decision != "" {
		prefix = mark + " "
	}
	return prefix + item.compact(c.edited, width-text.Width(prefix)), ""
}

func (c *approvalChoices) scopeLabel(width int, mark string) string {
	action := c.action()
	if action.remember == "" {
		return ""
	}
	if _, scope := c.caption(c.Selected(), width, mark); scope != "" && c.rows.Shows(c.Selected()) {
		return ""
	}
	if span := " " + rememberedSpan(action.remember) + " "; text.Width(span) <= width {
		return span
	}
	return " " + string(action.remember) + " "
}

// feedbackRow is the denial in force, or the one that feedback already written
// waits for.
func (c *approvalChoices) feedbackRow() int {
	if c.action().decision == protocol.DecisionDeny {
		return c.Selected()
	}
	if c.rows.Words.Empty() {
		return -1
	}
	return slices.Index(c.Items(), approvalAction{decision: protocol.DecisionDeny})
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

// switchable reports whether the arrows widen or narrow the verdict in force.
func (c *approvalChoices) switchable() bool {
	return c.action().remember != "" && len(c.approval.Remember) > 1
}

func (c *approvalChoices) setScope(index int) {
	index = min(max(index, 0), len(c.approval.Remember)-1)
	if index != c.scope {
		c.scope = index
		c.SetItems(approvalOptions(c.approval, index))
	}
}
