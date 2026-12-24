package terminal

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/timezone"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	pluginChoiceRows   = 6
	maxPluginViewPages = 50
)

type pluginScreens struct {
	screenHost
	service      Plugins
	commands     *commandCatalog
	workbench    *workbench.Store
	viewsChanged func()
	views        []pluginview.View
	open         *openPluginView
	dialog       *base.Dialog
}

type openPluginView struct {
	view  pluginview.View
	here  pluginview.Context
	form  map[string]string
	query *readerQuery
}

func (p *pluginScreens) loadPluginViews() {
	p.tasks.application(pluginViewsOperation,
		func(ctx context.Context) (pluginview.ViewCatalog, error) {
			return pluginview.ReadViews(ctx, p.service)
		},
		func(result pluginview.ViewCatalog, err error) {
			if err != nil {
				p.message(err.Error())
				return
			}
			for _, problem := range result.Problems {
				p.message(problem.Error())
			}
			p.views = result.Views
			if p.open != nil && !p.viewAvailable(p.open.view) {
				if p.reader.showing(p.open.query) {
					p.reader.dismiss()
				}
				p.open = nil
			}
			p.viewsChanged()
		},
	)
}

func samePluginView(left, right pluginview.View) bool {
	return left.InstallationID == right.InstallationID && left.ID == right.ID && left.Release == right.Release
}

func (p *pluginScreens) viewAvailable(view pluginview.View) bool {
	return slices.ContainsFunc(p.views, func(current pluginview.View) bool { return samePluginView(view, current) })
}

func viewCommandIdentity(view pluginview.View) string {
	return extensions.InstalledViewCommandPrefix + view.InstallationID + ":" + view.ID
}

func (p *pluginScreens) commandName(view pluginview.View) string {
	identity := viewCommandIdentity(view)
	if command, found := p.commands.lookup(identity); found {
		return command.Name
	}
	return identity
}

func (p *pluginScreens) registerViewCommands(host *app) {
	names := make(map[string]int)
	for _, view := range p.views {
		names[view.ID]++
	}
	for _, view := range p.views {
		descriptor := extensions.CommandDescriptor{
			Name: viewCommandIdentity(view), Title: view.Title, Category: commandCategoryExtensions,
		}
		run := func(argument string) error { return p.runPluginView(view, argument) }
		var available func(*app) extensions.CommandAvailability
		if view.HostAction != "" {
			descriptor.Arguments, run, available = p.hostAction(host, view)
		} else if usage := pluginViewUsage(view); usage != "" {
			descriptor.Arguments = extensions.Optional(usage)
		}
		if _, taken := p.commands.lookup(view.ID); !taken && names[view.ID] == 1 {
			descriptor.Name, descriptor.Aliases = view.ID, []string{descriptor.Name}
		}
		if err := p.commands.add(view.InstallationID, descriptor, "", func(argument string, accept func()) {
			accept()
			if err := run(argument); err != nil {
				p.message(err.Error())
			}
		}, available); err != nil {
			p.message(err.Error())
		}
	}
}

func (p *pluginScreens) hostAction(host *app, view pluginview.View) (extensions.Arguments, func(string) error, func(*app) extensions.CommandAvailability) {
	admitted := func() bool { return p.viewAvailable(view) }
	switch view.HostAction {
	case extension.TerminalRecordFeedback:
		source := view.Contribution.Source
		return extensions.Required("<json>"), func(argument string) error { return host.recordLatestFeedback(source, argument) }, nil
	case extension.TerminalImportSession:
		return extensions.Required("<path>"), func(path string) error { return host.lifecycle.prepareSessionImport(path, admitted) }, availableWithSessionTransfer
	case extension.TerminalExportSession:
		return extensions.Required("<archive|markdown|trajectory> [path]"), func(argument string) error { return host.lifecycle.exportSession(argument, admitted) }, availableWithSessionTransfer
	default:
		panic("unrecognized admitted terminal host action: " + view.HostAction)
	}
}

func pluginViewUsage(view pluginview.View) string {
	var forms []string
	var fields []string
	for _, input := range view.List.Input {
		if input.Value.Form != nil {
			fields = append(fields, "["+strings.ToLower(input.Value.Form.Title)+"]")
		}
	}
	if len(fields) > 0 {
		forms = append(forms, strings.Join(fields, " "))
	}
	for _, action := range view.Actions {
		usage := action.ID
		if action.Target == extension.TerminalActionRow {
			usage += " <" + strings.ToLower(jsontext.Pointer(view.List.Key).LastToken()) + ">"
		}
		forms = append(forms, usage)
	}
	return strings.Join(forms, " | ")
}

func (p *pluginScreens) pluginViewContext() pluginview.Context {
	zone, _ := timezone.Host()
	return pluginview.Context{Workspace: p.session.current.Workspace.Path, WorkspaceID: p.session.current.Workspace.ID, TimeZone: zone}
}

func (p *pluginScreens) runPluginView(view pluginview.View, argument string) error {
	here := p.pluginViewContext()
	words := strings.Fields(argument)
	if len(words) > 0 {
		if action, found := view.Action(words[0]); found {
			return p.startPluginViewAction(view, here, action, strings.Join(words[1:], " "))
		}
	}
	fields, err := view.ListForm(here)
	if err != nil {
		return err
	}
	if len(words) > len(fields) {
		return extensions.Optional(pluginViewUsage(view)).UsageError(p.commandName(view))
	}
	form := make(map[string]string, len(fields))
	for index, field := range fields {
		form[field.Path] = field.Initial
		if index < len(words) {
			form[field.Path] = words[index]
		}
	}
	p.showPluginView(view, here, form)
	return nil
}

func (p *pluginScreens) showPluginView(view pluginview.View, here pluginview.Context, form map[string]string) {
	var watch *protocol.Topic
	name := view.List.Refresh
	if name == "" && view.ContributionID != "" {
		name = protocol.TopicContribution
	}
	if name != "" {
		watch = &protocol.Topic{Name: name}
		switch name {
		case protocol.TopicContribution:
			watch.Source = &view.Contribution.Source
		case protocol.TopicHooks, protocol.TopicSkills, protocol.TopicWorkspace:
			watch.WorkspaceID = here.WorkspaceID
		}
	}
	command := p.commandName(view)
	query := &readerQuery{
		status: "loading " + strings.ToLower(view.Title), watch: watch,
		available: func() bool { return p.viewAvailable(view) },
		read: func(ctx context.Context) (readerDocument, error) {
			page, err := p.readPluginView(ctx, view, here, form)
			if err != nil {
				return readerDocument{}, err
			}
			return pluginViewDocument(view, command, page), nil
		},
	}
	p.open = &openPluginView{view: view, here: here, form: form, query: query}
	p.reader.show(query)
}

func (p *pluginScreens) readPluginView(ctx context.Context, view pluginview.View, here pluginview.Context, form map[string]string) (pluginview.Page, error) {
	var collected pluginview.Page
	var pages pagination.Traversal
	for pages.Pages() < maxPluginViewPages {
		input, err := view.ListInput(here, form, pages.Cursor())
		if err != nil {
			return pluginview.Page{}, err
		}
		output, err := p.readPluginViewPage(ctx, view, input)
		if err != nil {
			return pluginview.Page{}, err
		}
		page, err := view.Page(output)
		if err != nil {
			return pluginview.Page{}, err
		}
		collected.Rows = append(collected.Rows, page.Rows...)
		collected.Summary = page.Summary
		if page.Next == "" || view.List.Paging == nil {
			return collected, nil
		}
		if err := pages.Advance(page.Next); err != nil {
			return pluginview.Page{}, fmt.Errorf("plugin view: %w", err)
		}
	}
	return pluginview.Page{}, fmt.Errorf("plugin view exceeds the %d-page limit; narrow the query", maxPluginViewPages)
}

func (p *pluginScreens) readPluginViewPage(ctx context.Context, view pluginview.View, input jsontext.Value) (jsontext.Value, error) {
	if view.ContributionID == "" {
		return p.service.QueryJSON(ctx, view.List.Method, input)
	}
	request, err := view.Request(view.List.Method, input)
	if err != nil {
		return nil, err
	}
	response, err := p.service.CallPlugin(ctx, request, "")
	if err != nil {
		return nil, err
	}
	return response.Output, nil
}

func pluginViewDocument(view pluginview.View, command string, page pluginview.Page) readerDocument {
	var facts []string
	for _, column := range view.List.Summary {
		if value := pluginViewValue(page.Summary, column.Field); value != "" {
			facts = append(facts, column.Title+" "+value)
		}
	}
	if usage := pluginViewUsage(view); usage != "" {
		facts = append(facts, "/"+command+" "+usage)
	}
	document := readerDocument{Title: view.Title, Detail: strings.Join(facts, format.Separator)}
	if len(page.Rows) == 0 {
		return paragraphDocument(view.Title, document.Detail, []string{"Nothing to show."})
	}

	table := factTable{columns: []factColumn{{}}, rows: make([][]string, len(page.Rows))}
	for _, column := range view.List.Columns {
		table.columns = append(table.columns, factColumn{title: column.Title})
	}
	for i, row := range page.Rows {
		table.rows[i] = []string{row.Text(view.List.Key)}
		for _, column := range view.List.Columns {
			table.rows[i] = append(table.rows[i], pluginViewValue(row, column.Field))
		}
	}
	document.Sections = []toolSection{table.section("")}
	return document
}

func pluginViewValue(row pluginview.Row, field string) string {
	value, found := row.Field(field)
	if !found {
		return ""
	}
	switch value.Kind() {
	case 'n':
		return ""
	case 't':
		return "yes"
	case 'f':
		return "no"
	case '{':
		var members map[string]jsontext.Value
		if json.Unmarshal(value, &members) == nil {
			return strings.Join(slices.Sorted(maps.Keys(members)), ", ")
		}
	case '[':
		var items []string
		if json.Unmarshal(value, &items) == nil {
			return strings.Join(items, ", ")
		}
	case '"':
		written := row.Text(field)
		if at, err := time.Parse(time.RFC3339, written); err == nil {
			return at.Local().Format(factTimeLayout)
		}
		return written
	}
	return row.Text(field)
}

func (p *pluginScreens) startPluginViewAction(view pluginview.View, here pluginview.Context, action protocol.PluginTerminalAction, key string) error {
	key = strings.TrimSpace(key)
	if action.Target == extension.TerminalActionView {
		if key != "" {
			return fmt.Errorf("/%s %s does not accept a row key", p.commandName(view), action.ID)
		}
		return p.preparePluginViewAction(view, here, action, nil, "")
	}
	if key == "" {
		return fmt.Errorf("/%s %s needs a %s", p.commandName(view), action.ID, strings.ToLower(jsontext.Pointer(view.List.Key).LastToken()))
	}
	if err := p.requireFreeAction(view, action, key); err != nil {
		return err
	}
	var form map[string]string
	if p.open != nil && p.open.here == here && samePluginView(p.open.view, view) {
		form = p.open.form
	} else {
		fields, err := view.ListForm(here)
		if err != nil {
			return err
		}
		form = make(map[string]string, len(fields))
		for _, field := range fields {
			form[field.Path] = field.Initial
		}
	}
	p.tasks.application(pluginViewOperation,
		func(ctx context.Context) (pluginview.Row, error) {
			page, err := p.readPluginView(ctx, view, here, form)
			if err != nil {
				return nil, err
			}
			return selectPluginViewRow(view, page.Rows, key)
		},
		func(row pluginview.Row, err error) {
			if err != nil {
				p.message(err.Error())
				return
			}
			if err := p.preparePluginViewAction(view, here, action, row, row.Text(view.List.Key)); err != nil {
				p.message(err.Error())
			}
		},
	)
	return nil
}

func selectPluginViewRow(view pluginview.View, rows []pluginview.Row, key string) (pluginview.Row, error) {
	var exact, prefixed []pluginview.Row
	for _, row := range rows {
		value := row.Text(view.List.Key)
		if value == key {
			exact = append(exact, row)
		} else if strings.HasPrefix(value, key) {
			prefixed = append(prefixed, row)
		}
	}
	if len(exact) > 0 {
		prefixed = exact
	}
	switch len(prefixed) {
	case 1:
		return prefixed[0], nil
	case 0:
		return nil, fmt.Errorf("%s has no %s %s", view.Title, strings.ToLower(jsontext.Pointer(view.List.Key).LastToken()), key)
	default:
		return nil, fmt.Errorf("%s %s matches %d rows", strings.ToLower(jsontext.Pointer(view.List.Key).LastToken()), key, len(prefixed))
	}
}

func (p *pluginScreens) preparePluginViewAction(view pluginview.View, here pluginview.Context, action protocol.PluginTerminalAction, row pluginview.Row, key string) error {
	if err := p.requireFreeAction(view, action, key); err != nil {
		return err
	}
	fields, err := view.ActionForm(action, here, row)
	if err != nil {
		return err
	}
	run := func(form map[string]string) {
		if !action.Confirm {
			p.runPluginViewAction(view, here, action, row, key, form)
			return
		}
		subject := view.Title
		if key != "" {
			subject += " " + key
		}
		p.confirm(action.Title, action.Title+" "+subject+"?", action.Title, "", func() {
			p.runPluginViewAction(view, here, action, row, key, form)
		})
	}
	if len(fields) == 0 {
		run(nil)
		return nil
	}
	p.openPluginViewForm(view, action, key, fields, run)
	return nil
}

func (p *pluginScreens) requireFreeAction(view pluginview.View, action protocol.PluginTerminalAction, key string) error {
	if !p.viewAvailable(view) {
		return fmt.Errorf("%s is no longer available", view.Title)
	}
	if !view.Mutates(action) {
		return nil
	}
	if p.workbench == nil {
		return workbench.ErrUnavailable
	}
	if pending, found := p.workbench.PendingInstalledCommand(pluginViewSlot(view, action, key)); found {
		return fmt.Errorf("previous %s unconfirmed · /plugins check %s", action.Title, pending.CommandID)
	}
	return nil
}

func pluginViewSlot(view pluginview.View, action protocol.PluginTerminalAction, key string) string {
	return "plugin-view:" + view.InstallationID + "/" + view.ID + "/" + action.ID + "/" + key
}

func (p *pluginScreens) runPluginViewAction(view pluginview.View, here pluginview.Context, action protocol.PluginTerminalAction, row pluginview.Row, key string, form map[string]string) {
	if err := p.requireFreeAction(view, action, key); err != nil {
		p.message(err.Error())
		return
	}
	slot := pluginViewSlot(view, action, key)
	p.status.notify(strings.ToLower(action.Title) + format.Separator + view.Title)
	started := p.tasks.application(pluginViewOperation,
		func(ctx context.Context) (struct{}, error) {
			request, err := view.ActionRequest(action, here, row, form)
			if err != nil {
				return struct{}{}, err
			}
			if view.Mutates(action) {
				return struct{}{}, p.workbench.SubmitInstalledCommand(ctx, p.service, slot, p.replayPolicy, request)
			}
			_, err = p.service.CallPlugin(ctx, request, "")
			return struct{}{}, err
		},
		func(_ struct{}, err error) {
			if err != nil {
				message := action.Title + " failed: " + err.Error()
				if p.workbench != nil {
					if pending, found := p.workbench.PendingInstalledCommand(slot); found {
						message = action.Title + " unconfirmed · /plugins check " + string(pending.CommandID) + " · " + err.Error()
					}
				}
				p.message(message)
				return
			}
			p.message(view.Title + format.Separator + strings.ToLower(action.Title) + " done")
			p.reader.reload()
		},
	)
	if !started {
		p.message("another plugin view action is running")
	}
}

func (p *pluginScreens) openPluginViewForm(view pluginview.View, action protocol.PluginTerminalAction, key string, fields []pluginview.FormField, submit func(map[string]string)) {
	if p.dialog != nil {
		p.dialog.Dismiss()
		p.dialog = nil
	}
	generation := p.session.context
	values := make(map[string]func() string, len(fields))
	controls := make([]base.Field, 0, len(fields))
	for _, field := range fields {
		switch field.Kind {
		case extension.TerminalFormChoice, extension.TerminalFormBoolean:
			options := field.Options
			if field.Kind == extension.TerminalFormBoolean {
				options = []string{"true", "false"}
			}
			entries := make([]base.Option[string], 0, len(options))
			for _, option := range options {
				entries = append(entries, base.Option[string]{Label: option, Value: option})
			}
			choice := base.NewSelect(base.SelectConfig[string]{Same: base.Equal[string], Label: field.Title, Initial: field.Initial, Rows: min(len(options), pluginChoiceRows), Options: entries})
			values[field.Path] = func() string {
				option, ok := choice.Chosen()
				if !ok {
					return ""
				}
				return option.Value
			}
			controls = append(controls, choice)
		default:
			text := base.NewText(base.TextConfig{Label: field.Title, Initial: field.Initial})
			text.SetClipboard(p.clipboard)
			values[field.Path] = text.Text
			controls = append(controls, text)
		}
	}
	form := kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: controls,
		},
		Scope:  p.theme.Scope(),
		Glyphs: p.glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	}
	form.Behavior.Keys = base.DefaultFormKeys()
	var dialog *base.Dialog
	dismiss := func() {
		if p.dialog == dialog {
			dialog.Dismiss()
			p.dialog = nil
		}
	}
	form.Behavior.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if p.dialog != dialog || !p.session.context.current(generation) {
			return scene.Unchanged, nil
		}
		if err := p.requireFreeAction(view, action, key); err != nil {
			return scene.Unchanged, err
		}
		entered := make(map[string]string, len(values))
		for path, value := range values {
			entered[path] = value()
		}
		dismiss()
		submit(entered)
		return scene.Applied, nil
	}

	body := kit.NewForm(form)
	title := action.Title + format.Separator + view.Title
	if key != "" {
		title += format.Separator + key
	}
	dialog = p.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   title,
			Content: body.Element(), CloseRequest: dismiss,
		},
		Scope:  p.theme.Scope(),
		Glyphs: p.glyphs,
		Where:  layout.Placement{Width: standardDialogWidth, Height: tallDialogHeight},
		Fit:    true,
	})
	p.dialog = dialog
	dialog.Show()
}
