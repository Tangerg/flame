package terminal

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/timezone"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
)

const (
	pluginChoiceRows   = 6
	maxPluginViewPages = 50
)

type pluginScreens struct {
	screenHost
	service      Plugins
	commands     *commandCatalog
	viewsChanged func()
	views        []pluginview.View
	open         *openPluginView
	dialog       *control.Dialog
}

type openPluginView struct {
	view  pluginview.View
	here  pluginview.Context
	form  map[string]string
	query *readerQuery
}

func (p *pluginScreens) loadPluginViews() {
	p.tasks.application(pluginViewsOperation,
		retry.UntilReached(func(ctx context.Context) (pluginview.ViewCatalog, error) {
			return pluginview.ReadViews(ctx, p.service)
		}),
		func(result pluginview.ViewCatalog, err error) {
			if err != nil {
				warnFailed(p, "read the views of the plugins", err)
				return
			}
			if len(result.Problems) > 0 {
				p.Warn(errors.Join(result.Problems...).Error())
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
			Name: viewCommandIdentity(view), Title: view.Title, Category: commandCategoryPlugins,
		}
		var runHostAction func(string) error
		var available func(*app) extensions.CommandAvailability
		if view.HostAction != "" {
			descriptor.Arguments, runHostAction, available = p.hostAction(host, view)
		} else if usage := pluginViewUsage(view); usage != "" {
			descriptor.Arguments = extensions.Optional(usage)
		}
		if _, taken := p.commands.lookup(view.ID); !taken && names[view.ID] == 1 {
			descriptor.Name, descriptor.Aliases = view.ID, []string{descriptor.Name}
		}
		if err := p.commands.add(view.InstallationID, descriptor, "", func(argument string, accept func()) {
			var err error
			if runHostAction == nil {
				err = p.runPluginView(view, argument, accept)
			} else {
				accept()
				err = runHostAction(argument)
			}
			if err != nil {
				p.Warn(err.Error())
			}
		}, available); err != nil {
			p.Warn(err.Error())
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
	case extension.TerminalShowContext:
		return extensions.Arguments{}, func(string) error { host.screens.context.ShowContext(admitted); return nil }, nil
	case extension.TerminalCompactSession:
		return extensions.Optional("[what to keep or leave out]"), host.screens.context.Compact, availableWithoutActiveRun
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
	return pluginview.Context{Workspace: p.session.Workspace.Path, WorkspaceID: p.session.Workspace.ID, TimeZone: zone}
}

func (p *pluginScreens) runPluginView(view pluginview.View, argument string, accept func()) error {
	here := p.pluginViewContext()
	words := strings.Fields(argument)
	if len(words) > 0 {
		if action, found := view.Action(words[0]); found {
			return p.startPluginViewAction(view, here, action, strings.Join(words[1:], " "), accept)
		}
	}
	accept()
	fields, err := view.ListForm(here)
	if err != nil {
		return err
	}
	// A text field at the end takes the rest of the line.
	if last := len(fields) - 1; last >= 0 && len(words) > len(fields) && fields[last].Kind == extension.TerminalFormText {
		words = append(words[:last], strings.Join(words[last:], " "))
	}
	if len(words) > len(fields) {
		return extensions.Optional(pluginViewUsage(view)).UsageError(p.commandName(view))
	}
	p.showPluginView(view, here, listForm(fields, words))
	return nil
}

func listForm(fields []pluginview.FormField, words []string) map[string]string {
	form := make(map[string]string, len(fields))
	for index, field := range fields {
		if index < len(words) {
			form[field.Path] = words[index]
		} else if field.Kind != extension.TerminalFormWorkspace {
			form[field.Path] = field.Initial
		}
	}
	return form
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
		subject: strings.ToLower(view.Title), watch: watch,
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
	response, err := p.service.QueryPlugin(ctx, request)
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
		var problem protocol.FailureData
		if json.Unmarshal(value, &problem) == nil && problem.Code != "" {
			return failure.Explain(&problem)
		}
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

func (p *pluginScreens) startPluginViewAction(view pluginview.View, here pluginview.Context, action protocol.PluginTerminalAction, key string, accept func()) error {
	key = strings.TrimSpace(key)
	if action.Target == extension.TerminalActionView {
		if key != "" {
			return fmt.Errorf("/%s %s does not accept a row key", p.commandName(view), action.ID)
		}
		if p.tasks.operations.Active(pluginViewOperation) {
			return pluginViewOperation.busy()
		}
		accept()
		return p.preparePluginViewAction(view, here, action, nil, "")
	}
	if key == "" {
		return fmt.Errorf("/%s %s needs a %s", p.commandName(view), action.ID, strings.ToLower(jsontext.Pointer(view.List.Key).LastToken()))
	}
	var form map[string]string
	if p.open != nil && p.open.here == here && samePluginView(p.open.view, view) {
		form = p.open.form
	} else {
		fields, err := view.ListForm(here)
		if err != nil {
			return err
		}
		form = listForm(fields, nil)
	}
	if !p.tasks.application(pluginViewOperation,
		func(ctx context.Context) (pluginview.Row, error) {
			page, err := p.readPluginView(ctx, view, here, form)
			if err != nil {
				return nil, err
			}
			return selectPluginViewRow(view, page.Rows, key)
		},
		func(row pluginview.Row, err error) {
			if err != nil {
				warnFailed(p, "find "+key+" in "+view.Title, err)
				return
			}
			if err := p.preparePluginViewAction(view, here, action, row, row.Text(view.List.Key)); err != nil {
				p.Warn(err.Error())
			}
		},
	) {
		return pluginViewOperation.busy()
	}
	accept()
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
		return nil, fmt.Errorf("there is no such %s", strings.ToLower(jsontext.Pointer(view.List.Key).LastToken()))
	default:
		return nil, fmt.Errorf("it matches %d rows", len(prefixed))
	}
}

func (p *pluginScreens) preparePluginViewAction(view pluginview.View, here pluginview.Context, action protocol.PluginTerminalAction, row pluginview.Row, key string) error {
	if err := p.requireView(view); err != nil {
		return err
	}
	if view.Mutates(action) {
		calls, err := unconfirmedPluginCalls(p.service)
		if err != nil {
			return err
		}
		slot := pluginViewSlot(view, action, key)
		if at := slices.IndexFunc(calls, func(call journal.Entry) bool { return call.Plugin.Slot == slot }); at >= 0 {
			return errors.New(unconfirmedAction(action, calls[at].ID))
		}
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
		p.confirm(action.Title+"?", action.Title, subject, func() {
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

func (p *pluginScreens) requireView(view pluginview.View) error {
	if !p.viewAvailable(view) {
		return fmt.Errorf("%s is no longer available", view.Title)
	}
	return nil
}

func unconfirmedAction(action protocol.PluginTerminalAction, call mutation.CommandID) string {
	return action.Title + " is not confirmed, check it with " + checkPluginCall(call)
}

func pluginViewSlot(view pluginview.View, action protocol.PluginTerminalAction, key string) string {
	return "plugin-view:" + view.InstallationID + "/" + view.ID + "/" + action.ID + "/" + key
}

func (p *pluginScreens) runPluginViewAction(view pluginview.View, here pluginview.Context, action protocol.PluginTerminalAction, row pluginview.Row, key string, form map[string]string) {
	if err := p.requireView(view); err != nil {
		p.Warn(err.Error())
		return
	}
	started := p.tasks.announcing(p, strings.ToLower(action.Title)+format.Separator+view.Title).application(pluginViewOperation,
		func(ctx context.Context) (struct{}, error) {
			request, err := view.ActionRequest(action, here, row, form)
			if err != nil {
				return struct{}{}, err
			}
			if view.Mutates(action) {
				return struct{}{}, p.service.SubmitPluginCall(ctx, pluginViewSlot(view, action, key), request)
			}
			_, err = p.service.QueryPlugin(ctx, request)
			return struct{}{}, err
		},
		func(_ struct{}, err error) {
			if err != nil {
				problem := action.Title + " failed"
				if open, ok := errors.AsType[*journal.Unanswered](err); ok {
					problem, err = unconfirmedAction(action, open.Entry.ID), open.Cause
				}
				p.Warn(problem + ": " + err.Error())
				return
			}
			p.Tell(view.Title + format.Separator + strings.ToLower(action.Title) + " done")
			p.reader.reload()
		},
	)
	if !started {
		p.Warn(pluginViewOperation.busy().Error())
	}
}

func (p *pluginScreens) openPluginViewForm(view pluginview.View, action protocol.PluginTerminalAction, key string, fields []pluginview.FormField, submit func(map[string]string)) {
	if p.dialog != nil {
		p.dialog.Dismiss()
		p.dialog = nil
	}
	generation := p.session.context
	values := make([]func(map[string]string), 0, len(fields))
	controls := make([]*base.Field, 0, len(fields))
	for _, field := range fields {
		switch field.Kind {
		case extension.TerminalFormChoice, extension.TerminalFormBoolean:
			options := field.Options
			if field.Kind == extension.TerminalFormBoolean {
				options = []string{"true", "false"}
			}
			choice := base.NewSelect(base.SelectConfig[string]{Initial: field.Initial, OptionsConfig: base.OptionsConfig[string]{
				Items: base.Options(options...), MaxRows: pluginChoiceRows, Row: control.DrawOption[string](p.theme),
			}})
			values = append(values, func(entered map[string]string) { entered[field.Path] = choice.Value() })
			controls = append(controls, base.NewField(base.FieldConfig{Label: field.Title, Control: choice}))
		default:
			editor, entry := control.LineField(field.Title, base.EditorConfig{Initial: field.Initial, Clipboard: p.clipboard}, nil)
			initial := editor.Revision()
			values = append(values, func(entered map[string]string) {
				// Re-entering the same path deliberately selects the folder now at that path.
				if field.Kind != extension.TerminalFormWorkspace || editor.Revision() != initial {
					entered[field.Path] = editor.Text()
				}
			})
			controls = append(controls, entry)
		}
	}
	title := action.Title + format.Separator + view.Title
	if key != "" {
		title += format.Separator + key
	}
	var dialog *control.Dialog
	dismiss := func() {
		if p.dialog == dialog {
			dialog.Dismiss()
			p.dialog = nil
		}
	}
	dialog = p.stack.Form(control.FormConfig{
		Title: title, Fields: controls, Verb: func() string { return "submit" }, Leave: "cancel", CloseRequest: dismiss,
		Submit: func(base.SubmissionID) (scene.ActionState, error) {
			if p.dialog != dialog || !p.session.context.current(generation) {
				return scene.Unchanged, nil
			}
			if err := p.requireView(view); err != nil {
				return scene.Unchanged, err
			}
			entered := make(map[string]string, len(values))
			for _, read := range values {
				read(entered)
			}
			dismiss()
			submit(entered)
			return scene.Applied, nil
		},
	})
	p.dialog = dialog
	dialog.Show()
}
