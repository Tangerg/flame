package delivery

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

func presentPluginInput(v plugin.Input) (protocol.PluginInput, error) {
	result := protocol.PluginInput{ID: v.ID, Secret: v.Secret, Required: v.Required, Server: v.Server.String(), Key: v.Key}
	switch v.Target {
	case plugin.Environment:
		result.Target = protocol.PluginInputEnvironment
	case plugin.Header:
		result.Target = protocol.PluginInputHeader
	case plugin.Authorization:
		result.Target = protocol.PluginInputAuthorization
	default:
		return protocol.PluginInput{}, fmt.Errorf("plugin: project input target %q", v.Target)
	}
	return result, nil
}

var pluginThemeSchemes = wireVocabulary[plugin.ThemeScheme, protocol.PluginThemeScheme]{
	{plugin.ThemeDark, protocol.PluginThemeDark},
	{plugin.ThemeLight, protocol.PluginThemeLight},
}

var pluginComponentKinds = wireVocabulary[plugin.ComponentKind, protocol.PluginComponentType]{
	{plugin.ComponentManifestField, protocol.PluginComponentManifestField},
	{plugin.ComponentFlameExtension, protocol.PluginComponentFlameExtension},
	{plugin.ComponentExtensionField, protocol.PluginComponentExtensionField},
	{plugin.ComponentContribution, protocol.PluginComponentContribution},
	{plugin.ComponentMCP, protocol.PluginComponentMCP},
	{plugin.ComponentMCPServer, protocol.PluginComponentMCPServer},
	{plugin.ComponentSkills, protocol.PluginComponentSkills},
	{plugin.ComponentSkill, protocol.PluginComponentSkill},
}

var pluginDiagnosticCodes = wireVocabulary[plugin.DiagnosticCode, protocol.PluginDiagnosticCode]{
	{plugin.DiagnosticUnknownField, protocol.PluginDiagnosticUnknownField},
	{plugin.DiagnosticInvalidDeclaration, protocol.PluginDiagnosticInvalidDeclaration},
	{plugin.DiagnosticUnsupportedContribution, protocol.PluginDiagnosticUnsupportedContribution},
	{plugin.DiagnosticComponentLimit, protocol.PluginDiagnosticComponentLimit},
	{plugin.DiagnosticInvalidDependencies, protocol.PluginDiagnosticInvalidDependencies},
	{plugin.DiagnosticUnavailableComponent, protocol.PluginDiagnosticUnavailableComponent},
}

func presentPluginTheme(v plugin.Theme) protocol.PluginTheme {
	colors := protocol.PluginThemeColors{Background: v.Colors.Background, Foreground: v.Colors.Foreground, Accent: v.Colors.Accent, Muted: v.Colors.Muted, Border: v.Colors.Border}
	return protocol.PluginTheme{ID: v.ID, Title: v.Title, Scheme: pluginThemeSchemes.mustWire(v.Scheme), Colors: colors}
}

func presentPluginSkill(v plugin.Skill) protocol.PluginSkill {
	result := protocol.PluginSkill{Name: v.Name, Description: v.Description}
	return result
}

func presentPluginServerDeclaration(v plugin.Server) (protocol.PluginServerDeclaration, error) {
	result := protocol.PluginServerDeclaration{Name: v.Name.String()}
	switch startup := v.Startup.(type) {
	case plugin.ManagedBackend:
		result.Type = protocol.PluginServerNode
		result.Entry = startup.Entry
	case plugin.DeclaredConnection:
		switch connection := startup.Connection.(type) {
		case mcpserver.StdioConnection:
			result.Type = protocol.PluginServerStdio
			result.Command, result.Args, result.Env, result.Dir = connection.Command, slices.Clone(connection.Args), maps.Clone(connection.Env), connection.Dir
		case mcpserver.HTTPConnection:
			result.Type = protocol.PluginServerHTTP
			result.URL, result.Headers = connection.URL, maps.Clone(connection.Headers)
		}
	default:
		return protocol.PluginServerDeclaration{}, fmt.Errorf("plugin: project server %q startup", v.Name)
	}
	return result, nil
}

func presentPluginDiagnostic(v plugin.Diagnostic) (protocol.PluginDiagnostic, error) {
	named, err := v.Component.Kind.Named()
	if err != nil {
		return protocol.PluginDiagnostic{}, err
	}
	component := protocol.PluginComponent{Type: pluginComponentKinds.mustWire(v.Component.Kind)}
	if named {
		component.Name = new(v.Component.Name)
	}
	return protocol.PluginDiagnostic{Component: component, Code: pluginDiagnosticCodes.mustWire(v.Code)}, nil
}

func presentPluginRelease(release plugin.Release) (protocol.PluginRelease, error) {
	v := release.Declaration()
	servers, err := presentAllOrError(v.Servers, presentPluginServerDeclaration)
	if err != nil {
		return protocol.PluginRelease{}, err
	}
	inputs, err := presentAllOrError(v.Inputs, presentPluginInput)
	if err != nil {
		return protocol.PluginRelease{}, err
	}
	diagnostics, err := presentAllOrError(v.Diagnostics, presentPluginDiagnostic)
	if err != nil {
		return protocol.PluginRelease{}, err
	}
	return protocol.PluginRelease{
		Digest: release.Digest().String(), Name: v.Name, Version: v.Version, Description: v.Description,
		Components:    presentAll(v.Components, presentClientComponent),
		TerminalViews: presentAll(v.TerminalViews, presentTerminalView),
		Points: presentAll(v.Points, func(value plugin.Point) protocol.PluginPoint {
			return protocol.PluginPoint{ID: value.ID.String(), Contract: string(value.Contract.Bytes())}
		}),
		PointValues: presentAll(v.PointValues, func(value plugin.PointValue) protocol.PluginPointValue {
			return protocol.PluginPointValue{ID: value.ID.String(), Contract: string(value.Contract.Bytes()), Value: string(value.Value.Bytes())}
		}),
		Contributions: presentAll(v.Contributions, presentContribution),
		Servers:       servers,
		Inputs:        inputs,
		Themes:        presentAll(v.Themes, presentPluginTheme),
		Locales: presentAll(v.Locales, func(item plugin.Locale) protocol.PluginLocale {
			return protocol.PluginLocale{Tag: item.Tag, Title: item.Title}
		}),
		Skills:      presentAll(v.Skills, presentPluginSkill),
		Diagnostics: diagnostics,
	}, nil
}

func presentAll[T, R any](values []T, present func(T) R) []R {
	presented := make([]R, 0, len(values))
	for _, value := range values {
		presented = append(presented, present(value))
	}
	return presented
}

func presentAllOrError[T, R any](values []T, present func(T) (R, error)) ([]R, error) {
	presented := make([]R, 0, len(values))
	for _, value := range values {
		item, err := present(value)
		if err != nil {
			return nil, err
		}
		presented = append(presented, item)
	}
	return presented, nil
}

func presentClientComponent(value plugin.ClientComponent) protocol.PluginClientComponent {
	var selector *protocol.PluginRendererSelector
	if value.Selector != nil {
		selector = &protocol.PluginRendererSelector{Type: value.Selector.Kind, Name: value.Selector.Name, Shape: value.Selector.Shape}
	}
	return protocol.PluginClientComponent{Selector: selector, ID: value.ID.String(), Title: value.Title, LocalizedTitles: value.LocalizedTitles, ToolCategory: value.ToolCategory, TargetView: value.TargetView, Scope: value.Scope, Placement: value.Placement, Entry: value.Entry, Export: value.Export, Contribution: value.Contribution.String(), Material: value.Material, SettingsIntent: value.SettingsIntent, InlineResult: value.InlineResult}
}

func presentContribution(value plugin.Contribution) protocol.PluginContribution {
	presented := protocol.PluginContribution{SelectionRoles: value.SelectionRoles(), Background: value.Background, AfterRun: value.AfterRun, ID: value.ID.String(), Server: value.Server.String(), Export: value.Export, Contract: string(value.Contract.Bytes()), Requires: []protocol.PluginRequirement{}}
	for _, requirement := range value.Requires {
		presented.Requires = append(presented.Requires, protocol.PluginRequirement{ID: requirement.ID.String(), Contract: string(requirement.Contract.Bytes()), Optional: requirement.Optional})
	}
	return presented
}

func presentInstallation(inspection plugins.Inspection) (*protocol.PluginInstallation, error) {
	view := inspection.View
	realization, err := presentPluginRealization(inspection.Realization)
	if err != nil {
		return nil, err
	}
	presentation, err := presentPluginPresentation(inspection.Presentation)
	if err != nil {
		return nil, err
	}
	inputStates, err := presentPluginInputStates(view.Inputs)
	if err != nil {
		return nil, err
	}
	disabledServers := make([]string, 0, len(view.DisabledServers))
	for _, name := range view.DisabledServers {
		disabledServers = append(disabledServers, name.String())
	}
	selected, err := presentPluginRelease(inspection.Selected)
	if err != nil {
		return nil, err
	}
	result := &protocol.PluginInstallation{Realization: realization, Presentation: presentation, ID: view.ID.String(), Source: view.Source, Selected: selected, Enabled: view.Enabled, InputStates: inputStates, DisabledServers: disabledServers, DisabledSkills: slices.Clone(view.DisabledSkills)}
	if inspection.Staged != nil {
		staged, err := presentPluginRelease(*inspection.Staged)
		if err != nil {
			return nil, err
		}
		result.Staged = &staged
	}
	return result, nil
}

func presentPluginInputStates(inputs map[string]plugin.InputState) (map[string]protocol.PluginInputState, error) {
	states := make(map[string]protocol.PluginInputState, len(inputs))
	for id, input := range inputs {
		switch input.Presence() {
		case plugin.InputUnset:
			states[id] = protocol.PluginInputState{Type: protocol.PluginInputUnset}
		case plugin.InputConfigured:
			states[id] = protocol.PluginInputState{Type: protocol.PluginInputConfigured}
		case plugin.InputValue:
			value, _ := input.Value()
			states[id] = protocol.PluginInputState{Type: protocol.PluginInputValue, Value: new(value)}
		default:
			return nil, fmt.Errorf("plugin: project input presence %q", input.Presence())
		}
	}
	return states, nil
}

func presentPluginRealization(realization plugins.Realization) (protocol.PluginRealization, error) {
	switch realization.Release {
	case plugins.ReleaseAvailable:
		var backends []string
		for _, name := range realization.UnavailableBackends {
			backends = append(backends, name.String())
		}
		return protocol.PluginRealization{Type: protocol.PluginRealizationAvailable, UnavailableBackends: backends}, nil
	case plugins.ReleaseUnavailable:
		return protocol.PluginRealization{Type: protocol.PluginRealizationReleaseUnavailable}, nil
	default:
		return protocol.PluginRealization{}, fmt.Errorf("plugin: project release state %q", realization.Release)
	}
}

func presentPluginPresentation(presentation plugins.Presentation) (protocol.PluginPresentation, error) {
	switch presentation {
	case plugins.PresentationAdmitted:
		return protocol.PluginPresentationAdmitted, nil
	case plugins.PresentationWithheld:
		return protocol.PluginPresentationWithheld, nil
	default:
		return "", fmt.Errorf("plugin: project presentation %q", presentation)
	}
}

func presentTerminalView(view plugin.TerminalView) protocol.PluginTerminalView {
	presented := protocol.PluginTerminalView{
		ID: view.ID, Title: view.Title, Contribution: view.Contribution.String(),
		List: protocol.PluginTerminalList{
			Method: view.List.Method, Input: presentTerminalInputs(view.List.Input),
			Rows: view.List.Rows, Key: view.List.Key, Refresh: protocol.RuntimeTopic(view.List.Refresh),
			Columns: make([]protocol.PluginTerminalColumn, 0, len(view.List.Columns)),
			Summary: presentAll(view.List.Summary, func(column plugin.TerminalColumn) protocol.PluginTerminalColumn {
				return protocol.PluginTerminalColumn{Title: column.Title, Field: column.Field}
			}),
		},
		Actions: make([]protocol.PluginTerminalAction, 0, len(view.Actions)),
	}
	if view.List.Paging != nil {
		presented.List.Paging = &protocol.PluginTerminalPaging{Input: view.List.Paging.Input, Output: view.List.Paging.Output}
	}
	for _, column := range view.List.Columns {
		presented.List.Columns = append(presented.List.Columns, protocol.PluginTerminalColumn{Title: column.Title, Field: column.Field})
	}
	for _, action := range view.Actions {
		presented.Actions = append(presented.Actions, protocol.PluginTerminalAction{
			ID: action.ID, Title: action.Title, Method: action.Method, Target: action.Target,
			Confirm: action.Confirm, Input: presentTerminalInputs(action.Input),
		})
	}
	return presented
}

func presentTerminalInputs(inputs []plugin.InputBinding) []protocol.PluginTerminalInput {
	presented := make([]protocol.PluginTerminalInput, 0, len(inputs))
	for _, input := range inputs {
		presented = append(presented, protocol.PluginTerminalInput{Path: input.Path, Value: presentTerminalBinding(input.Value)})
	}
	return presented
}

func presentTerminalBinding(binding plugin.Binding) protocol.PluginTerminalBinding {
	presented := protocol.PluginTerminalBinding{Source: binding.Source, Field: binding.Field, Context: binding.Context}
	if binding.Source == extension.TerminalBindingValue {
		presented.Value = string(binding.Literal.Bytes())
	}
	if binding.Form != nil {
		form := &protocol.PluginTerminalFormField{Title: binding.Form.Title, Kind: binding.Form.Kind, Options: slices.Clone(binding.Form.Options)}
		if binding.Form.Default != nil {
			value := presentTerminalBinding(*binding.Form.Default)
			form.Default = &value
		}
		presented.Form = form
	}
	return presented
}
