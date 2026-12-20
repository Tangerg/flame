package delivery

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentSources(bindings []plugins.ContributionBinding) ([]protocol.Source, error) {
	rows := make([]protocol.Source, len(bindings))
	for i, binding := range bindings {
		contract, err := plugincontract.ParseCapability(binding.Contract.Bytes())
		if err != nil {
			return nil, err
		}
		rows[i] = protocol.Source{
			InstallationID: binding.InstallationID().String(), Release: binding.Digest.String(),
			ContributionID: binding.ContributionID.String(), Contract: contract.Config().Reference,
			ContractDigest: binding.Contract.Digest().String(),
		}
	}
	return rows, nil
}

func presentPluginInput(v plugin.Input) protocol.PluginInput {
	return protocol.PluginInput{ID: v.ID, Secret: v.Secret, Required: v.Required, Server: v.Server.String(), Key: v.Key}
}

var pluginBackendRuntimes = wireVocabulary[plugin.BackendRuntime, protocol.PluginBackendRuntime]{
	{plugin.Native, protocol.PluginBackendNative},
	{plugin.Node, protocol.PluginBackendNode},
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

func presentPluginServerDeclaration(v plugin.Server) protocol.PluginServerDeclaration {
	return protocol.PluginServerDeclaration{Name: v.Name.String(), Runtime: pluginBackendRuntimes.mustWire(v.Runtime), Entry: v.Entry, Args: v.Args}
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
	diagnostics, err := presentAllOrError(v.Diagnostics, presentPluginDiagnostic)
	if err != nil {
		return protocol.PluginRelease{}, err
	}
	return protocol.PluginRelease{
		ReleaseSummary: protocol.ReleaseSummary{Digest: release.Digest().String(), Name: v.Name, PackageVersion: v.Version, Description: v.Description, Isolated: v.Isolated},
		ReleaseDeclarations: protocol.ReleaseDeclarations{
			Components:    presentAll(v.Components, presentClientComponent),
			TerminalViews: presentAll(v.TerminalViews, presentTerminalView),
			Points: presentAll(v.Points, func(value plugin.Point) protocol.PluginPoint {
				return protocol.PluginPoint{ID: value.ID.String(), Contract: value.Contract.String()}
			}),
			PointValues: presentAll(v.PointValues, func(value plugin.PointValue) protocol.PluginPointValue {
				return protocol.PluginPointValue{ID: value.ID.String(), Contract: value.Contract.String(), Value: value.Value.String()}
			}),
			Contributions: presentAll(v.Contributions, presentContribution),
			Servers:       presentAll(v.Servers, presentPluginServerDeclaration),
			Inputs:        presentAll(v.Inputs, presentPluginInput),
			Themes:        presentAll(v.Themes, presentPluginTheme),
			Locales: presentAll(v.Locales, func(item plugin.Locale) protocol.PluginLocale {
				return protocol.PluginLocale{Tag: item.Tag, Title: item.Title}
			}),
			Skills:      presentAll(v.Skills, presentPluginSkill),
			Diagnostics: diagnostics},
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
		selector = &protocol.PluginRendererSelector{Type: value.Selector.Kind, Name: value.Selector.Name, Server: value.Selector.Server.String(), Shape: value.Selector.Shape}
	}
	return protocol.PluginClientComponent{Selector: selector, ID: value.ID.String(), Title: value.Title, LocalizedTitles: value.LocalizedTitles, ToolCategory: value.ToolCategory, TargetView: value.TargetView, Scope: value.Scope, Placement: value.Placement, Entry: value.Entry, Export: value.Export, Contribution: value.Contribution.String(), Material: value.Material, SettingsIntent: value.SettingsIntent, InlineResult: value.InlineResult}
}

func presentContribution(value plugin.Contribution) protocol.PluginContribution {
	presented := protocol.PluginContribution{SelectionRoles: value.SelectionRoles(), Background: value.Background, AfterRun: value.AfterRun, ID: value.ID.String(), Server: value.Server.String(), Contract: value.Contract.String(), Requires: []protocol.PluginRequirement{}}
	for _, requirement := range value.Requires {
		presented.Requires = append(presented.Requires, protocol.PluginRequirement{ID: requirement.ID.String(), Contract: requirement.Contract.String(), Optional: requirement.Optional})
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
	result.FollowCatalog = inspection.FollowCatalog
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
		ID: view.ID, Title: view.Title, Contribution: view.Contribution.String(), HostAction: view.HostAction,
	}
	if view.List != nil {
		presented.List = &protocol.PluginTerminalList{
			Method: view.List.Method, Input: presentTerminalInputs(view.List.Input),
			Rows: view.List.Rows, Key: view.List.Key, Refresh: protocol.RuntimeTopic(view.List.Refresh),
			Columns: presentAll(view.List.Columns, func(column plugin.TerminalColumn) protocol.PluginTerminalColumn {
				return protocol.PluginTerminalColumn(column)
			}),
			Summary: presentAll(view.List.Summary, func(column plugin.TerminalColumn) protocol.PluginTerminalColumn {
				return protocol.PluginTerminalColumn(column)
			}),
		}
		if view.List.Paging != nil {
			presented.List.Paging = new(protocol.PluginTerminalPaging(*view.List.Paging))
		}
		presented.Actions = presentAll(view.Actions, func(action plugin.TerminalAction) protocol.PluginTerminalAction {
			return protocol.PluginTerminalAction{
				ID: action.ID, Title: action.Title, Method: action.Method, Target: action.Target,
				Confirm: action.Confirm, Input: presentTerminalInputs(action.Input),
			}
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
		presented.Value = binding.Literal.String()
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
