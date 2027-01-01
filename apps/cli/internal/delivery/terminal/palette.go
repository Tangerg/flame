package terminal

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
)

func (a *app) chooseCommand(item base.Candidate) {
	name := item.Text
	if err := a.commands.refusal(name, a); err != nil {
		a.status.Warn(err.Error())
		return
	}
	if a.commands.forAgent(name) {
		a.composer.Controller().Replace(0, 0, 0, commandPrefix+name+" ")
		a.focusPrompt()
		return
	}
	if a.commands.arguments(name).Required() {
		if !a.composer.Controller().Empty() {
			a.status.Warn("/" + name + " needs arguments, stash or send the draft first")
			return
		}
		a.composer.Controller().SetText("/" + name + " ")
		a.focusPrompt()
		return
	}
	a.runCommand(name, "", func() {})
}

func (a *app) showCommandPalette() {
	a.palette.Search()
}

func (a *app) newCommandPalette(title string, catalog *commandCatalog, choose func(base.Candidate)) *control.PickerDialog[base.Candidate] {
	return control.NewPickerDialog(control.PickerDialogConfig[base.Candidate]{
		Stack: a.stack, Title: title,
		Verb: func(item base.Candidate) string {
			switch {
			case catalog.forAgent(item.Text):
				return "insert"
			case catalog.arguments(item.Text).Required():
				return "add arguments"
			default:
				return "run"
			}
		},
		PickerConfig: control.PickerConfig[base.Candidate]{
			Placeholder: "search commands", Column: commandDetailColumn, Choose: choose,
			Source: func(_ context.Context, query string, deliver func(base.Matches[base.Candidate])) {
				deliver(base.Matches[base.Candidate]{Items: catalog.choices(query, a)})
			},
			Label:   base.Candidate.DisplayLabel,
			Detail:  func(item base.Candidate) string { return item.Detail },
			Aside:   func(item base.Candidate) text.Line { return text.Line{{Text: catalog.shortcut(item.Text)}} },
			Matched: func(item base.Candidate) ([]int, []int) { return item.LabelMatches, item.DetailMatches },
			Heading: func(item base.Candidate) (string, bool) { return item.Label, item.Text == "" },
		},
	})
}

// choices are the commands for a palette. Found ones name their category
// themselves.
func (c *commandCatalog) choices(query string, host *app) []base.Candidate {
	query = strings.TrimPrefix(strings.TrimSpace(query), commandPrefix)
	if query == "" {
		return c.grouped(host)
	}
	found := c.search(query, host, func(command base.Command, availability extensions.CommandAvailability) string {
		return commandDetail(command, availability) + format.Separator + c.category(command.Name)
	})
	items := found.worded
	if len(items) == 0 {
		items = found.spelled
	}
	for i := range items {
		items[i] = items[i].WithPrefix(commandPrefix)
	}
	return items
}
