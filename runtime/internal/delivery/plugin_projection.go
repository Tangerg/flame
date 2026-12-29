package delivery

import (
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func presentPluginInput(v plugin.Input) protocol.PluginInput {
	return protocol.PluginInput{PluginLabel: protocol.PluginLabel(v.Label.Titled(v.ID)), ID: v.ID, Secret: v.Secret, Required: v.Required, Key: v.Key}
}

var pluginMethodKinds = wireVocabulary[frame.MethodKind, protocol.PluginMethodKind]{
	{frame.Query, protocol.PluginQuery},
	{frame.Command, protocol.PluginCommand},
}

var pluginAudiences = wireVocabulary[plugins.Audience, protocol.PluginAudience]{
	{plugins.Host, protocol.PluginAudienceHost},
	{plugins.Professional, protocol.PluginAudienceProfessional},
}

var pluginBackendRuntimes = wireVocabulary[plugin.BackendRuntime, protocol.PluginBackendRuntime]{
	{plugin.Native, protocol.PluginBackendNative},
	{plugin.Node, protocol.PluginBackendNode},
}

var pluginRealizations = wireVocabulary[plugins.Realization, protocol.PluginRealization]{
	{plugins.RealizationAvailable, protocol.PluginRealizationAvailable},
	{plugins.RealizationUnavailable, protocol.PluginRealizationUnavailable},
	{plugins.RealizationUnsupported, protocol.PluginRealizationUnsupported},
}

var pluginPresentations = wireVocabulary[plugins.Presentation, protocol.PluginPresentation]{
	{plugins.PresentationAdmitted, protocol.PluginPresentationAdmitted},
	{plugins.PresentationWithheld, protocol.PluginPresentationWithheld},
}

var pluginInputStates = wireVocabulary[plugin.InputPresence, protocol.PluginInputStateType]{
	{plugin.InputUnset, protocol.PluginInputUnset},
	{plugin.InputConfigured, protocol.PluginInputConfigured},
	{plugin.InputValue, protocol.PluginInputValue},
}

var pluginThemeSchemes = wireVocabulary[plugin.ThemeScheme, protocol.PluginThemeScheme]{
	{plugin.ThemeDark, protocol.PluginThemeDark},
	{plugin.ThemeLight, protocol.PluginThemeLight},
}

func presentPluginTheme(v plugin.Theme) protocol.PluginTheme {
	colors := protocol.PluginThemeColors{Background: v.Colors.Background, Foreground: v.Colors.Foreground, Accent: v.Colors.Accent, Muted: v.Colors.Muted, Border: v.Colors.Border}
	return protocol.PluginTheme{ID: v.ID, Title: v.Title, Scheme: pluginThemeSchemes.mustWire(v.Scheme), Colors: colors}
}

func presentPluginSkill(v plugin.Skill) protocol.PluginSkill {
	return protocol.PluginSkill{Name: v.Name, Description: v.Description}
}

func presentPluginBackend(v plugin.Backend) protocol.PluginBackend {
	return protocol.PluginBackend{Runtime: pluginBackendRuntimes.mustWire(v.Runtime), Entry: v.Entry, Args: v.Args, OnDemand: v.OnDemand}
}

func releaseSummary(release plugin.Release) protocol.ReleaseSummary {
	return protocol.ReleaseSummary{PluginLabel: protocol.PluginLabel(release.Label()), Digest: release.Digest().String(), Name: release.Name(), PackageVersion: release.Version(), Isolated: release.Isolated()}
}

func (h *handler) presentPluginRelease(id identity.InstallationID, release plugin.Release) *protocol.Release {
	v, omitted := release.Declaration(), release.Omissions()
	presented := &protocol.Release{
		ReleaseID: protocol.ReleaseID{InstallationID: id.String(), Release: release.Digest().String()},
		Summary:   releaseSummary(release),
		Omissions: protocol.ReleaseOmissions{
			Fields: omitted.Fields,
			Skills: presentAll(omitted.Skills, func(skill plugin.OmittedSkill) protocol.OmittedSkill { return protocol.OmittedSkill(skill) }),
		},
		ReleaseDeclarations: protocol.ReleaseDeclarations{
			Contributions: presentAll(v.Contributions, func(contribution plugin.Contribution) protocol.PluginContribution {
				return h.presentContribution(plugin.SourceOf(id, release, contribution), contribution)
			}),
			Points: presentAll(v.Points, presentPoint),
			Values: presentAll(v.PointValues, func(value plugin.PointValue) protocol.PluginPointValue {
				return presentPointValue(plugin.PointSourceOf(id, release, value), value.Value)
			}),
			Components:    presentAll(v.Components, presentClientComponent),
			TerminalViews: presentAll(v.TerminalViews, presentTerminalView),
			Inputs:        presentAll(v.Inputs, presentPluginInput),
			Themes:        presentAll(v.Themes, presentPluginTheme),
			Locales: presentAll(v.Locales, func(item plugin.Locale) protocol.PluginLocale {
				return protocol.PluginLocale{Tag: item.Tag, Title: item.Title}
			}),
			Skills: presentAll(v.Skills, presentPluginSkill),
		},
	}
	if v.Backend != nil {
		presented.Backend = new(presentPluginBackend(*v.Backend))
	}
	return presented
}

func presentPoint(point plugin.Point) protocol.PluginPoint {
	d := point.Contract.Definition()
	return protocol.PluginPoint{ID: point.ID.String(), Contract: d.Reference, Scope: d.Scope, Composition: d.Composition, Ordering: d.Ordering, Optional: d.Optional, Attributes: d.Applicability, Value: d.Value}
}

func presentPointValue(source plugin.ContributionSource, value framevalue.JSON) protocol.PluginPointValue {
	return protocol.PluginPointValue{ID: source.Contribution.String(), Contract: source.Contract, Source: presentBindingSource(source), Value: value.Bytes()}
}

func presentAll[T, R any](values []T, present func(T) R) []R {
	presented := make([]R, 0, len(values))
	for _, value := range values {
		presented = append(presented, present(value))
	}
	return presented
}

func presentClientComponent(value plugin.ClientComponent) protocol.PluginClientComponent {
	var selector *protocol.PluginRendererSelector
	if v := value.Selector; v != nil {
		selector = &protocol.PluginRendererSelector{Kind: v.Kind, Name: v.Name, Shape: v.Shape}
	}
	return protocol.PluginClientComponent{Selector: selector, ID: value.ID.String(), Title: value.Title, LocalizedTitles: value.LocalizedTitles, ToolCategory: value.ToolCategory, TargetView: value.TargetView.String(), Scope: value.Scope, Placement: value.Placement, Entry: value.Entry, Export: value.Export, ContributionID: value.Contribution.String(), Material: value.Material, SettingsIntent: value.SettingsIntent, Resources: value.Resources, InlineResult: value.InlineResult}
}

func (h *handler) presentContribution(source plugin.ContributionSource, value plugin.Contribution) protocol.PluginContribution {
	config := value.Contract.Config()
	return protocol.PluginContribution{
		ID: value.ID.String(), Source: presentBindingSource(source), Composition: config.Composition, Scope: config.Scope,
		Roles: value.SelectionRoles(), Background: value.Background,
		Requirements: presentAll(value.Requires, func(requirement plugin.Requirement) protocol.PluginRequirement {
			return protocol.PluginRequirement{ID: requirement.ID.String(), Contract: requirement.Contract.Config().Reference, Optional: requirement.Optional}
		}),
		Operations: presentAll(value.Contract.Methods(), func(method frame.Method) protocol.PluginMethod {
			return h.pluginMethod(value.Contract, method)
		}),
	}
}

func presentInstallation(inspection plugins.Inspection) *protocol.PluginInstallation {
	view := inspection.View
	source := protocol.PackageSource{Kind: protocol.PackageCatalog, CatalogID: view.Source.CatalogID, EntryID: view.Source.EntryID, Ref: view.Source.Ref, SHA256: view.Source.SHA256.String()}
	if source.Ref != "" {
		source.Kind = protocol.PackageUpload
	}
	result := &protocol.PluginInstallation{
		Management: protocol.PluginManagement(inspection.Management), Version: inspection.Version,
		Realization: pluginRealizations.mustWire(inspection.Realization), Presentation: pluginPresentations.mustWire(inspection.Presentation),
		ID: view.ID.String(), Source: source, Selected: releaseSummary(inspection.Selected),
		Enabled: view.Enabled, Inputs: presentPluginInputStates(view.Inputs), DisabledSkills: slices.Clone(view.DisabledSkills),
		FollowCatalogID: inspection.FollowCatalog,
	}
	if !inspection.DistributionDigest.IsZero() {
		result.DistributionDigest = inspection.DistributionDigest.String()
	}
	if inspection.Staged != nil {
		result.Staged = new(releaseSummary(*inspection.Staged))
	}
	return result
}

func presentPluginInputStates(inputs map[string]plugin.InputState) map[string]protocol.PluginInputState {
	states := make(map[string]protocol.PluginInputState, len(inputs))
	for id, input := range inputs {
		state := protocol.PluginInputState{State: pluginInputStates.mustWire(input.Presence())}
		if value, readable := input.Value(); readable {
			state.Value = &value
		}
		states[id] = state
	}
	return states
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

func presentTerminalInputs(inputs map[string]plugin.Binding) []protocol.PluginTerminalInput {
	presented := make([]protocol.PluginTerminalInput, 0, len(inputs))
	for _, path := range slices.Sorted(maps.Keys(inputs)) {
		presented = append(presented, protocol.PluginTerminalInput{Path: path, Value: presentTerminalBinding(inputs[path])})
	}
	return presented
}

func presentTerminalBinding(binding plugin.Binding) protocol.PluginTerminalBinding {
	if binding.Form == nil {
		return presentTerminalFill(binding.Fill)
	}
	form := &protocol.PluginTerminalFormField{Title: binding.Form.Title, Kind: binding.Form.Kind, Options: binding.Form.Options}
	if binding.Form.Default != nil {
		form.Default = new(presentTerminalFill(*binding.Form.Default))
	}
	return protocol.PluginTerminalBinding{Source: binding.Source(), Form: form}
}

func presentTerminalFill(fill plugin.Fill) protocol.PluginTerminalBinding {
	presented := protocol.PluginTerminalBinding{Source: fill.Source(), Field: fill.Row, Context: fill.Context}
	if fill.Value != (framevalue.JSON{}) {
		presented.Value = fill.Value.Bytes()
	}
	return presented
}
