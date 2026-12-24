package terminal

import (
	"slices"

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
	rows     *wordedChoices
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
	keys := reviewListKeys(base.DefaultListKeys())
	// Enter answers the request, wherever its verdict has scrolled to.
	keys.Rebind(base.Activate)
	c.List = base.NewList(base.ListConfig[approvalAction]{RowsConfig: base.RowsConfig[approvalAction]{
		Items: options, Keys: keys, Look: theme,
		Row: func(view base.RowView, row base.Row[approvalAction]) {
			view = c.rows.labelView(view, row.At)
			style, mark := view.Band(row.Selected), theme.Glyphs.Free
			if row.Selected {
				mark = theme.Glyphs.Taken
			}
			verdict, scope := row.Item.label(c.edited)
			reach := style
			if row.Selected && row.Item.remember == protocol.ApprovalRuleScopeGlobal {
				reach.FG = theme.Warning.FG
			}
			line := append(text.Of(mark+" "+numberedLabel(row.At, verdict), style), text.Of(scope, reach)...)
			kit.Split{Start: line, Ellipsis: theme.Glyphs.Ellipsis}.Draw(view.View)
		},
	}})
	c.Select(slices.Index(options, initial))
	c.rows = &wordedChoices{choiceRows: c.List, words: feedback, wordsRow: c.feedbackRow, label: func(row, _ int) int {
		option, _ := c.At(row)
		verdict, scope := option.label(c.edited)
		return text.Width(theme.Glyphs.Taken + " " + numberedLabel(row, verdict) + scope)
	}}
	c.rows.mount()
	return c
}

// feedbackRow is the denial in force, or the one that feedback already written
// waits for.
func (c *approvalChoices) feedbackRow() int {
	if c.action().decision == protocol.DecisionDeny {
		return c.Selected()
	}
	if c.rows.words.Empty() {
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
