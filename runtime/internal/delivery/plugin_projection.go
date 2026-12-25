package delivery

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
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
	return protocol.PluginInput{PluginLabel: protocol.PluginLabel(v.Label.Titled(v.ID)), ID: v.ID, Secret: v.Secret, Required: v.Required, ServerID: v.Server.String(), Key: v.Key}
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
	return protocol.PluginSkill{ID: v.Name, Name: v.Name, Description: v.Description}
}

func presentPluginServerDeclaration(v plugin.Server) protocol.PluginServerDeclaration {
	return protocol.PluginServerDeclaration{ID: v.Name.String(), OnDemand: v.OnDemand, Runtime: pluginBackendRuntimes.mustWire(v.Runtime), Entry: v.Entry, Args: v.Args}
}

func presentPluginDiagnostic(v plugin.Diagnostic) (protocol.PluginDiagnostic, error) {
	named, err := v.Component.Kind.Named()
	if err != nil {
		return protocol.PluginDiagnostic{}, err
	}
	issue := protocol.PluginDiagnostic{Kind: pluginComponentKinds.mustWire(v.Component.Kind), Code: pluginDiagnosticCodes.mustWire(v.Code)}
	if named {
		issue.ComponentID = v.Component.Name
	}
	return issue, nil
}

func releaseSummary(release plugin.Release) protocol.ReleaseSummary {
	return protocol.ReleaseSummary{PluginLabel: protocol.PluginLabel(release.Label()), Digest: release.Digest().String(), Name: release.Name(), PackageVersion: release.Version(), Isolated: release.Isolated()}
}

func (s *Handler) presentPluginRelease(id protocol.ReleaseID, release plugin.Release) (*protocol.Release, error) {
	v := release.Declaration()
	diagnostics, err := presentAllOrError(v.Diagnostics, presentPluginDiagnostic)
	if err != nil {
		return nil, err
	}

	installation, err := identity.ParseInstallation(id.InstallationID)
	if err != nil {
		return nil, err
	}
	origin, err := mcpserver.InstallationOrigin(installation)
	if err != nil {
		return nil, err
	}
	components, err := presentAllOrError(v.Components, func(c plugin.ClientComponent) (protocol.PluginClientComponent, error) {
		return presentClientComponent(origin, c)
	})
	if err != nil {
		return nil, err
	}
	contributions, err := presentAllOrError(v.Contributions, func(c plugin.Contribution) (protocol.PluginContribution, error) {
		return s.presentContribution(id, c)
	})
	if err != nil {
		return nil, err
	}
	points, err := presentAllOrError(v.Points, func(p plugin.Point) (protocol.PluginPoint, error) {
		contract, err := plugincontract.ParsePoint(p.Contract.Bytes())
		if err != nil {
			return protocol.PluginPoint{}, err
		}
		d := contract.Definition()
		return protocol.PluginPoint{ID: p.ID.String(), Contract: d.Reference, Scope: d.Scope, Composition: string(d.Composition), Ordering: string(d.Ordering), Optional: d.Optional, Attributes: d.Applicability, Value: d.Value}, nil
	})
	if err != nil {
		return nil, err
	}
	values, err := presentAllOrError(v.PointValues, func(p plugin.PointValue) (protocol.PluginPointValue, error) {
		contract, err := plugincontract.ParsePoint(p.Contract.Bytes())
		if err != nil {
			return protocol.PluginPointValue{}, err
		}
		source := protocol.Source{InstallationID: id.InstallationID, Release: id.Release, ContributionID: p.ID.String(), Contract: contract.Definition().Reference, ContractDigest: p.Contract.Digest().String()}
		return protocol.PluginPointValue{ID: p.ID.String(), Contract: source.Contract, Source: source, Value: p.Value.Bytes()}, nil
	})
	if err != nil {
		return nil, err
	}
	return &protocol.Release{ReleaseID: id, Summary: releaseSummary(release), ReleaseDeclarations: protocol.ReleaseDeclarations{
		Assets: presentAll(v.Assets, func(a plugin.Asset) protocol.Asset {
			return protocol.Asset{Path: a.Path, Purpose: protocol.AssetPurpose(a.Purpose), ComponentID: a.ComponentID, Bytes: strconv.FormatInt(a.Bytes, 10), MediaType: assetMediaType(a.Path), SHA256: a.Digest.String()}
		}),
		Components: components, TerminalViews: presentAll(v.TerminalViews, presentTerminalView),
		Points: points, Values: values, Contributions: contributions,
		Servers: presentAll(v.Servers, presentPluginServerDeclaration),
		Inputs:  presentAll(v.Inputs, presentPluginInput),
		Themes:  presentAll(v.Themes, presentPluginTheme),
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

func presentClientComponent(origin mcpserver.Origin, value plugin.ClientComponent) (protocol.PluginClientComponent, error) {
	var selector *protocol.PluginRendererSelector
	if v := value.Selector; v != nil {
		selector = &protocol.PluginRendererSelector{Kind: v.Kind, Name: v.Name, Shape: v.Shape}
		if v.Kind == extension.RendererMCPTool {
			server, err := mcpserver.NewID(origin, v.Server)
			if err != nil {
				return protocol.PluginClientComponent{}, err
			}
			selector.ServerID = server.Key()
		}
	}
	return protocol.PluginClientComponent{Selector: selector, ID: value.ID.String(), Title: value.Title, LocalizedTitles: value.LocalizedTitles, ToolCategory: value.ToolCategory, TargetView: value.TargetView, Scope: value.Scope, Placement: value.Placement, Entry: value.Entry, Export: value.Export, ContributionID: value.Contribution.String(), Material: value.Material, SettingsIntent: value.SettingsIntent, Resources: value.Resources, InlineResult: value.InlineResult}, nil
}

func (s *Handler) presentContribution(id protocol.ReleaseID, value plugin.Contribution) (protocol.PluginContribution, error) {
	contract, err := plugincontract.ParseCapability(value.Contract.Bytes())
	if err != nil {
		return protocol.PluginContribution{}, err
	}
	config := contract.Config()
	source := protocol.Source{InstallationID: id.InstallationID, Release: id.Release, ContributionID: value.ID.String(), Contract: config.Reference, ContractDigest: value.Contract.Digest().String()}
	presented := protocol.PluginContribution{
		ID: value.ID.String(), ServerID: value.Server.String(), Source: source, Composition: string(config.Composition), Scope: config.Scope,
		Roles: value.SelectionRoles(), Background: value.Background, AfterRun: value.AfterRun,
		Operations: presentAll(contract.Methods(), func(method frame.Method) protocol.PluginMethod {
			return s.pluginMethod(contract, method)
		}),
	}
	for _, requirement := range value.Requires {
		required, err := plugincontract.ParseCapability(requirement.Contract.Bytes())
		if err != nil {
			return protocol.PluginContribution{}, err
		}
		presented.Requirements = append(presented.Requirements, protocol.PluginRequirement{ID: requirement.ID.String(), Contract: required.Config().Reference, Optional: requirement.Optional})
	}
	return presented, nil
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

	source := protocol.PackageSource{Kind: protocol.PackageCatalog, CatalogID: view.Source.CatalogID, EntryID: view.Source.EntryID, Ref: view.Source.Ref, SHA256: view.Source.SHA256.String()}
	if source.Ref != "" {
		source.Kind = protocol.PackageUpload
	}
	result := &protocol.PluginInstallation{
		Management: protocol.PluginManagement(inspection.Management), Version: inspection.Version, Realization: realization, Presentation: presentation,
		ID: view.ID.String(), Source: source, Selected: releaseSummary(inspection.Selected),
		Enabled: view.Enabled, Inputs: inputStates, DisabledServers: disabledServers, DisabledSkills: slices.Clone(view.DisabledSkills),
		FollowCatalogID: inspection.FollowCatalog,
	}
	if !inspection.DistributionDigest.IsZero() {
		result.DistributionDigest = inspection.DistributionDigest.String()
	}
	for _, server := range inspection.Realization.UnavailableBackends {
		result.UnavailableBackends = append(result.UnavailableBackends, server.String())
	}
	if inspection.Staged != nil {
		result.Staged = new(releaseSummary(*inspection.Staged))
	}
	return result, nil
}

func presentPluginInputStates(inputs map[string]plugin.InputState) (map[string]protocol.PluginInputState, error) {
	states := make(map[string]protocol.PluginInputState, len(inputs))
	for id, input := range inputs {
		switch input.Presence() {
		case plugin.InputUnset:
			states[id] = protocol.PluginInputState{State: protocol.PluginInputUnset}
		case plugin.InputConfigured:
			states[id] = protocol.PluginInputState{State: protocol.PluginInputConfigured}
		case plugin.InputValue:
			value, _ := input.Value()
			states[id] = protocol.PluginInputState{State: protocol.PluginInputValue, Value: new(value)}
		default:
			return nil, fmt.Errorf("plugin: project input presence %q", input.Presence())
		}
	}
	return states, nil
}

func presentPluginRealization(realization plugins.Realization) (protocol.PluginRealization, error) {
	switch realization.Release {
	case plugins.ReleaseAvailable:
		return protocol.PluginRealizationAvailable, nil
	case plugins.ReleaseUnavailable:
		return protocol.PluginRealizationUnavailable, nil
	default:
		return "", fmt.Errorf("plugin: project release state %q", realization.Release)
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
		ID: view.ID, Title: view.Title, ContributionID: view.Contribution.String(), HostAction: view.HostAction,
	}
	if view.List != nil {
		presented.List = &protocol.PluginTerminalList{
			Method: view.List.Method, Input: presentTerminalInputs(view.List.Input),
			Rows: view.List.Rows, Key: view.List.Key, Refresh: protocol.TopicName(view.List.Refresh),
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
		presented.Value = binding.Literal.Bytes()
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
