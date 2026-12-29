package pluginview

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type View struct {
	protocol.PluginTerminalView
	protocol.ReleaseID
	Contribution protocol.PluginContribution
}

type Package struct {
	protocol.PluginInstallation
	Release protocol.Release
	Problem error
}

// Called reports whether a person means this plugin: by its title, its package
// or its installation.
func Called(plugin protocol.PluginInstallation, name string) bool {
	return strings.EqualFold(plugin.Selected.Title, name) || plugin.Selected.Name == name || plugin.ID == name
}

func Named(plugins []protocol.PluginInstallation, name string) (protocol.PluginInstallation, error) {
	var called []protocol.PluginInstallation
	for _, plugin := range plugins {
		if Called(plugin, name) {
			called = append(called, plugin)
		}
	}
	switch len(called) {
	case 0:
		return protocol.PluginInstallation{}, errors.New("there is no such plugin")
	case 1:
		return called[0], nil
	}
	installations := make([]string, len(called))
	for i, plugin := range called {
		installations[i] = plugin.ID
	}
	return protocol.PluginInstallation{}, fmt.Errorf("%d plugins have this name, use one of %s", len(called), strings.Join(installations, ", "))
}

type Catalog interface {
	ListPlugins(context.Context) ([]protocol.PluginInstallation, error)
	GetPluginRelease(context.Context, protocol.ReleaseID) (*protocol.Release, error)
}

func Packages(ctx context.Context, source Catalog) ([]Package, error) {
	return readPackages(ctx, source, func(protocol.PluginInstallation) bool { return true })
}

func readPackages(ctx context.Context, source Catalog, include func(protocol.PluginInstallation) bool) ([]Package, error) {
	installations, err := source.ListPlugins(ctx)
	if err != nil {
		return nil, err
	}
	packages := make([]Package, 0, len(installations))
	for _, installation := range installations {
		if !include(installation) {
			continue
		}
		id := protocol.ReleaseID{InstallationID: installation.ID, Release: installation.Selected.Digest}
		release, err := source.GetPluginRelease(ctx, id)
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		if err == nil && (release == nil || release.ReleaseID != id) {
			err = protocol.ErrInvalidResponse
		}
		item := Package{PluginInstallation: installation}
		if err != nil {
			if errors.Is(err, conversation.ErrDisconnected) || errors.Is(err, protocol.ErrUnauthenticated) ||
				errors.Is(err, protocol.ErrForbidden) || errors.Is(err, protocol.ErrRevisionMismatch) || errors.Is(err, protocol.ErrScopeMismatch) {
				return nil, err
			}
			item.Problem = fmt.Errorf("plugin %s release: %w", installation.Selected.Name, err)
		} else {
			item.Release = *release
		}
		packages = append(packages, item)
	}
	return packages, nil
}

type ViewCatalog struct {
	Views    []View
	Problems []error
}

func ReadViews(ctx context.Context, source Catalog) (ViewCatalog, error) {
	packages, err := readPackages(ctx, source, func(installation protocol.PluginInstallation) bool {
		return installation.Presentation == protocol.PluginPresentationAdmitted
	})
	if err != nil {
		return ViewCatalog{}, fmt.Errorf("plugin views: %w", err)
	}
	var result ViewCatalog
	for _, installation := range packages {
		if installation.Problem != nil {
			result.Problems = append(result.Problems, installation.Problem)
			continue
		}
		release := installation.Release
		for _, declared := range release.TerminalViews {
			view := View{PluginTerminalView: declared, ReleaseID: release.ReleaseID}
			if declared.ContributionID != "" {
				index := slices.IndexFunc(release.Contributions, func(value protocol.PluginContribution) bool { return value.ID == declared.ContributionID })
				if index < 0 {
					result.Problems = append(result.Problems, fmt.Errorf("plugin %s view %s has no contribution %s", release.Summary.Name, declared.ID, declared.ContributionID))
					continue
				}
				view.Contribution = release.Contributions[index]
			}
			result.Views = append(result.Views, view)
		}
	}
	return result, nil
}

type Context struct {
	Workspace   string
	WorkspaceID string
	TimeZone    string
}

type Row map[string]jsontext.Value

func (r Row) Field(path string) (jsontext.Value, bool) {
	pointer := jsontext.Pointer(path)
	if pointer == "" || !pointer.IsValid() {
		return nil, false
	}
	segments := slices.Collect(pointer.Tokens())
	value, found := r[segments[0]]
	for _, segment := range segments[1:] {
		if !found {
			return nil, false
		}
		var object map[string]jsontext.Value
		if json.Unmarshal(value, &object) != nil {
			return nil, false
		}
		value, found = object[segment]
	}
	return value, found
}

func (r Row) Text(path string) string {
	value, found := r.Field(path)
	if !found {
		return ""
	}
	var text string
	if json.Unmarshal(value, &text) == nil {
		return text
	}
	return string(value)
}

type Page struct {
	Rows    []Row
	Summary Row
	Next    string
}

type FormField struct {
	Path    string
	Title   string
	Kind    extension.TerminalFormKind
	Options []string
	Initial string
}

func (v View) ListForm(scope Context) ([]FormField, error) {
	return formFields(v.List.Input, scope, nil)
}

func (v View) ActionForm(action protocol.PluginTerminalAction, scope Context, row Row) ([]FormField, error) {
	return formFields(action.Input, scope, row)
}

func (v View) Action(id string) (protocol.PluginTerminalAction, bool) {
	index := slices.IndexFunc(v.Actions, func(action protocol.PluginTerminalAction) bool { return action.ID == id })
	if index < 0 {
		return protocol.PluginTerminalAction{}, false
	}
	return v.Actions[index], true
}

func (v View) Mutates(action protocol.PluginTerminalAction) bool {
	return slices.ContainsFunc(v.Contribution.Operations, func(operation protocol.PluginMethod) bool {
		return operation.Name == action.Method && operation.Kind == protocol.PluginCommand
	})
}

func (v View) ListInput(scope Context, form map[string]string, cursor string) (jsontext.Value, error) {
	input := slices.Clone(v.List.Input)
	if v.List.Paging != nil {
		literal, err := json.Marshal(cursor)
		if err != nil {
			return nil, err
		}
		input = append(input, protocol.PluginTerminalInput{Path: v.List.Paging.Input, Value: protocol.PluginTerminalBinding{Source: extension.TerminalBindingValue, Value: literal}})
	}
	return encodeInput(input, scope, nil, form)
}

func (v View) ActionRequest(action protocol.PluginTerminalAction, scope Context, row Row, form map[string]string) (protocol.CallPluginRequest, error) {
	if (action.Target == extension.TerminalActionRow) != (row != nil) {
		return protocol.CallPluginRequest{}, errors.New("action target and selected row disagree")
	}
	input, err := encodeInput(action.Input, scope, row, form)
	if err != nil {
		return protocol.CallPluginRequest{}, err
	}
	return v.Request(action.Method, input)
}

func encodeInput(bindings []protocol.PluginTerminalInput, scope Context, row Row, form map[string]string) (jsontext.Value, error) {
	input := make(map[string]any)
	for _, binding := range bindings {
		value, err := inputValue(binding, scope, row, form)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", binding.Path, err)
		}
		if value == nil {
			continue
		}
		pointer := jsontext.Pointer(binding.Path)
		if pointer == "" || !pointer.IsValid() {
			return nil, fmt.Errorf("invalid input pointer %q", binding.Path)
		}
		if !place(input, slices.Collect(pointer.Tokens()), value) {
			return nil, fmt.Errorf("input %q overlaps another binding", binding.Path)
		}
	}
	return json.Marshal(input, json.Deterministic(true))
}

func (v View) Request(method string, encoded jsontext.Value) (protocol.CallPluginRequest, error) {
	for _, operation := range v.Contribution.Operations {
		if operation.Name != method {
			continue
		}
		if operation.Audience != "professional" || operation.Delivery != "single" || operation.Target != "installation" {
			return protocol.CallPluginRequest{}, fmt.Errorf("operation %s is not available to a terminal view", method)
		}
		return protocol.CallPluginRequest{
			InvocationTarget: protocol.InvocationTarget{Source: v.Contribution.Source, Operation: method, Target: framecall.Target{Scope: operation.Target, Reference: v.InstallationID}},
			Input:            encoded,
		}, nil
	}
	return protocol.CallPluginRequest{}, fmt.Errorf("operation %s is not in the contract", method)
}

func (v View) Page(encoded jsontext.Value) (Page, error) {
	var output Row
	if err := json.Unmarshal(encoded, &output); err != nil {
		return Page{}, fmt.Errorf("list output: %w", err)
	}
	var page Page
	if len(v.List.Summary) != 0 {
		page.Summary = output
	}
	rows, found := output.Field(v.List.Rows)
	if !found || rows.Kind() != '[' {
		return Page{}, fmt.Errorf("list output %q must contain the row array", v.List.Rows)
	}
	if err := json.Unmarshal(rows, &page.Rows); err != nil {
		return Page{}, fmt.Errorf("list rows: %w", err)
	}
	for _, row := range page.Rows {
		if row.Text(v.List.Key) == "" {
			return Page{}, fmt.Errorf("list row is missing key %q", v.List.Key)
		}
	}
	if paging := v.List.Paging; paging != nil {
		if raw, found := output.Field(paging.Output); found {
			if raw.Kind() != '"' {
				return Page{}, fmt.Errorf("list cursor %q must be a string", paging.Output)
			}
			if err := json.Unmarshal(raw, &page.Next); err != nil {
				return Page{}, fmt.Errorf("list cursor: %w", err)
			}
		}
	}
	return page, nil
}

func formFields(bindings []protocol.PluginTerminalInput, scope Context, row Row) ([]FormField, error) {
	var fields []FormField
	for _, binding := range bindings {
		form := binding.Value.Form
		if binding.Value.Source != extension.TerminalBindingForm || form == nil {
			continue
		}
		field := FormField{Path: binding.Path, Title: form.Title, Kind: form.Kind, Options: slices.Clone(form.Options)}
		if form.Default != nil {
			value, err := resolve(*form.Default, scope, row)
			if err != nil {
				return nil, fmt.Errorf("%s default: %w", binding.Path, err)
			}
			field.Initial = initialText(value)
		}
		fields = append(fields, field)
	}
	return fields, nil
}

func initialText(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case jsontext.Value:
		var text string
		if json.Unmarshal(typed, &text) == nil {
			return text
		}
		return string(typed)
	default:
		encoded, _ := json.Marshal(typed)
		return string(encoded)
	}
}

func inputValue(binding protocol.PluginTerminalInput, scope Context, row Row, form map[string]string) (any, error) {
	if binding.Value.Source != extension.TerminalBindingForm {
		return resolve(binding.Value, scope, row)
	}
	field := binding.Value.Form
	if field == nil {
		return nil, errors.New("form binding has no field")
	}
	entered, edited := form[binding.Path]
	if field.Kind == extension.TerminalFormWorkspace && !edited {
		if field.Default.Source == extension.TerminalBindingRow {
			// The row path is display text. Omit the change to retain the stored workspace.
			return nil, nil
		}
		return protocol.Locator{Kind: protocol.LocatorRoot, RootID: scope.WorkspaceID}, nil
	}
	return formValue(*field, entered)
}

func resolve(binding protocol.PluginTerminalBinding, scope Context, row Row) (any, error) {
	switch binding.Source {
	case extension.TerminalBindingValue:
		return binding.Value, nil
	case extension.TerminalBindingRow:
		value, found := row.Field(binding.Field)
		if !found {
			return nil, fmt.Errorf("row has no %s", binding.Field)
		}
		return value, nil
	case extension.TerminalBindingContext:
		switch binding.Context {
		case extension.TerminalContextWorkspace:
			return scope.Workspace, nil
		case extension.TerminalContextWorkspaceID:
			return scope.WorkspaceID, nil
		case extension.TerminalContextTimeZone:
			return scope.TimeZone, nil
		}
		return nil, fmt.Errorf("unknown context %q", binding.Context)
	default:
		return nil, fmt.Errorf("unknown binding source %q", binding.Source)
	}
}

func formValue(form protocol.PluginTerminalFormField, entered string) (any, error) {
	switch form.Kind {
	case extension.TerminalFormWorkspace:
		if entered == "" {
			return protocol.Locator{Kind: protocol.LocatorDefault}, nil
		}
		return protocol.Locator{Kind: protocol.LocatorHostPath, Path: entered}, nil
	case extension.TerminalFormText:
		return entered, nil
	case extension.TerminalFormChoice:
		if !slices.Contains(form.Options, entered) {
			return nil, fmt.Errorf("%s must be one of %s", form.Title, strings.Join(form.Options, ", "))
		}
		return entered, nil
	case extension.TerminalFormBoolean:
		value, err := strconv.ParseBool(entered)
		if err != nil {
			return nil, fmt.Errorf("%s must be true or false", form.Title)
		}
		return value, nil
	case extension.TerminalFormInteger:
		value, err := strconv.ParseInt(strings.TrimSpace(entered), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s must be a whole number", form.Title)
		}
		return value, nil
	case extension.TerminalFormNumber:
		value, err := strconv.ParseFloat(strings.TrimSpace(entered), 64)
		if err != nil {
			return nil, fmt.Errorf("%s must be a number", form.Title)
		}
		return value, nil
	default:
		return nil, fmt.Errorf("unknown form kind %q", form.Kind)
	}
}

func place(object map[string]any, segments []string, value any) bool {
	for _, name := range segments[:len(segments)-1] {
		child, present := object[name]
		if !present {
			child = make(map[string]any)
			object[name] = child
		}
		next, ok := child.(map[string]any)
		if !ok {
			return false
		}
		object = next
	}
	last := segments[len(segments)-1]
	if _, exists := object[last]; exists {
		return false
	}
	object[last] = value
	return true
}
