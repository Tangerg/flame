package persistence

import (
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type storedAsset struct {
	Path        string            `json:"path"`
	ComponentID string            `json:"componentId,omitempty"`
	Purpose     string            `json:"purpose"`
	Bytes       int64             `json:"bytes"`
	Digest      framevalue.Digest `json:"digest"`
}

type storedLabel struct {
	Title                 string            `json:"title,omitzero"`
	Description           string            `json:"description"`
	LocalizedTitles       map[string]string `json:"localizedTitles,omitzero"`
	LocalizedDescriptions map[string]string `json:"localizedDescriptions,omitzero"`
}

type storedDeclaration struct {
	storedLabel
	Protocol      string               `json:"protocol"`
	Assets        []storedAsset        `json:"assets"`
	Isolated      bool                 `json:"isolated,omitzero"`
	Name          string               `json:"name"`
	Version       string               `json:"version"`
	Servers       []storedServer       `json:"servers"`
	Contributions []storedContribution `json:"contributions"`
	Points        []storedPoint        `json:"points"`
	PointValues   []storedPointValue   `json:"pointValues"`
	Components    []storedComponent    `json:"components"`
	TerminalViews []storedTerminalView `json:"terminalViews"`
	Inputs        []storedInput        `json:"inputs"`
	Themes        []storedTheme        `json:"themes"`
	Locales       []storedLocale       `json:"locales"`
	Skills        []storedSkill        `json:"skills"`
	Diagnostics   []storedDiagnostic   `json:"diagnostics"`
}

type storedServer struct {
	Name            mcpserver.ServerName  `json:"name"`
	Runtime         plugin.BackendRuntime `json:"runtime"`
	Entry           string                `json:"entry"`
	ReceiptDatabase string                `json:"receiptDatabase,omitzero"`
	Args            []string              `json:"args,omitzero"`
	OnDemand        bool                  `json:"onDemand,omitzero"`
	Targets         []storedTarget        `json:"targets"`
}

type storedTarget struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

type storedContribution struct {
	ModelProviders []string              `json:"modelProviders"`
	Background     bool                  `json:"background"`
	AfterRun       bool                  `json:"afterRun,omitzero"`
	ID             plugin.ContributionID `json:"id"`
	Server         mcpserver.ServerName  `json:"server"`
	Contract       framevalue.JSON       `json:"contract"`
	Requires       []storedRequirement   `json:"requires"`
}

type storedRequirement struct {
	ID       plugin.ContributionID `json:"id"`
	Contract framevalue.JSON       `json:"contract"`
	Optional bool                  `json:"optional"`
}

type storedPoint struct {
	ID       plugin.ContributionID `json:"id"`
	Contract framevalue.JSON       `json:"contract"`
}

type storedPointValue struct {
	ID       plugin.ContributionID `json:"id"`
	Contract framevalue.JSON       `json:"contract"`
	Value    framevalue.JSON       `json:"value"`
}

type storedComponent struct {
	RuntimeProfile  string                        `json:"runtimeProfile"`
	LocalModules    []string                      `json:"localModules"`
	SharedModules   []string                      `json:"sharedModules"`
	ToolCategory    builtin.ToolCategory          `json:"toolCategory"`
	TargetView      string                        `json:"targetView"`
	Selector        *storedRendererSelector       `json:"selector,omitzero"`
	ID              plugin.ContributionID         `json:"id"`
	Title           string                        `json:"title"`
	LocalizedTitles map[string]string             `json:"localizedTitles"`
	Scope           extension.ComponentScope      `json:"scope"`
	Placement       extension.ComponentPlacement  `json:"placement"`
	Entry           string                        `json:"entry"`
	Export          string                        `json:"export"`
	Contribution    plugin.ContributionID         `json:"contribution"`
	Material        string                        `json:"material"`
	SettingsIntent  string                        `json:"settingsIntent"`
	Resources       []extension.ComponentResource `json:"resources,omitzero"`
	InlineResult    bool                          `json:"inlineResult,omitzero"`
}

type storedRendererSelector struct {
	Kind   extension.RendererSelectorKind `json:"kind"`
	Server mcpserver.ServerName           `json:"server,omitzero"`
	Name   string                         `json:"name"`
	Shape  extension.ResultShape          `json:"shape"`
}

type storedInput struct {
	storedLabel
	ID       string               `json:"id"`
	Secret   bool                 `json:"secret"`
	Required bool                 `json:"required"`
	Server   mcpserver.ServerName `json:"server"`
	Key      string               `json:"key"`
}

type storedTheme struct {
	ID     string             `json:"id"`
	Title  string             `json:"title"`
	Scheme plugin.ThemeScheme `json:"scheme"`
	Colors storedThemeColors  `json:"colors"`
}

type storedThemeColors struct {
	Background string `json:"background"`
	Foreground string `json:"foreground"`
	Accent     string `json:"accent"`
	Muted      string `json:"muted"`
	Border     string `json:"border"`
}

type storedLocale struct {
	Tag   string `json:"tag"`
	Title string `json:"title"`
	Entry string `json:"entry"`
}

type storedSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type storedDiagnostic struct {
	Component storedDiagnosticComponent `json:"component"`
	Code      plugin.DiagnosticCode     `json:"code"`
}

type storedDiagnosticComponent struct {
	Kind plugin.ComponentKind `json:"kind"`
	Name string               `json:"name"`
}

type storedTerminalView struct {
	ID           string                       `json:"id"`
	Title        string                       `json:"title"`
	Contribution plugin.ContributionID        `json:"contribution"`
	HostAction   extension.TerminalHostAction `json:"hostAction,omitzero"`
	List         *storedTerminalList          `json:"list,omitzero"`
	Actions      []storedTerminalAction       `json:"actions"`
}

type storedTerminalList struct {
	Method  string                 `json:"method"`
	Input   []storedInputBinding   `json:"input"`
	Rows    string                 `json:"rows"`
	Key     string                 `json:"key"`
	Refresh string                 `json:"refresh,omitempty"`
	Summary []storedTerminalColumn `json:"summary,omitempty"`
	Paging  *storedTerminalPaging  `json:"paging,omitzero"`
	Columns []storedTerminalColumn `json:"columns"`
}

type storedTerminalPaging struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

type storedTerminalColumn struct {
	Title string `json:"title"`
	Field string `json:"field"`
}

type storedTerminalAction struct {
	ID      string                         `json:"id"`
	Title   string                         `json:"title"`
	Method  string                         `json:"method"`
	Target  extension.TerminalActionTarget `json:"target"`
	Confirm bool                           `json:"confirm"`
	Input   []storedInputBinding           `json:"input"`
}

type storedInputBinding struct {
	Path  string        `json:"path"`
	Value storedBinding `json:"value"`
}

type storedBinding struct {
	Source  extension.TerminalBindingSource `json:"source"`
	Literal *framevalue.JSON                `json:"literal,omitzero"`
	Field   string                          `json:"field"`
	Context extension.TerminalContext       `json:"context"`
	Form    *storedFormField                `json:"form,omitzero"`
}

type storedFormField struct {
	Title   string                     `json:"title"`
	Default *storedBinding             `json:"default,omitzero"`
	Kind    extension.TerminalFormKind `json:"kind"`
	Options []string                   `json:"options"`
}

func convertEach[T, U any](values []T, convert func(T) U) []U {
	if values == nil {
		return nil
	}
	converted := make([]U, len(values))
	for index, value := range values {
		converted[index] = convert(value)
	}
	return converted
}

func storeDeclaration(declaration plugin.Declaration) storedDeclaration {
	return storedDeclaration{
		storedLabel: storedLabel(declaration.Label),
		Protocol:    plugincontract.Protocol,
		Assets:      convertEach(declaration.Assets, func(v plugin.Asset) storedAsset { return storedAsset(v) }),
		Isolated:    declaration.Isolated,
		Name:        declaration.Name,
		Version:     declaration.Version,
		Servers: convertEach(declaration.Servers, func(value plugin.Server) storedServer {
			return storedServer{
				Name: value.Name, Runtime: value.Runtime, Entry: value.Entry, ReceiptDatabase: value.ReceiptDatabase, Args: value.Args, OnDemand: value.OnDemand,
				Targets: convertEach(value.Targets, func(value plugin.Target) storedTarget { return storedTarget(value) }),
			}
		}),
		Contributions: convertEach(declaration.Contributions, func(value plugin.Contribution) storedContribution {
			return storedContribution{
				ModelProviders: value.ModelProviders, Background: value.Background, AfterRun: value.AfterRun, ID: value.ID, Server: value.Server,
				Contract: value.Contract,
				Requires: convertEach(value.Requires, func(value plugin.Requirement) storedRequirement { return storedRequirement(value) }),
			}
		}),
		Points:        convertEach(declaration.Points, func(value plugin.Point) storedPoint { return storedPoint(value) }),
		PointValues:   convertEach(declaration.PointValues, func(value plugin.PointValue) storedPointValue { return storedPointValue(value) }),
		Components:    convertEach(declaration.Components, storeComponent),
		TerminalViews: convertEach(declaration.TerminalViews, storeTerminalView),
		Inputs: convertEach(declaration.Inputs, func(value plugin.Input) storedInput {
			return storedInput{storedLabel: storedLabel(value.Label), ID: value.ID, Secret: value.Secret, Required: value.Required, Server: value.Server, Key: value.Key}
		}),
		Themes: convertEach(declaration.Themes, func(value plugin.Theme) storedTheme {
			return storedTheme{ID: value.ID, Title: value.Title, Scheme: value.Scheme, Colors: storedThemeColors(value.Colors)}
		}),
		Locales: convertEach(declaration.Locales, func(value plugin.Locale) storedLocale { return storedLocale(value) }),
		Skills:  convertEach(declaration.Skills, func(value plugin.Skill) storedSkill { return storedSkill(value) }),
		Diagnostics: convertEach(declaration.Diagnostics, func(value plugin.Diagnostic) storedDiagnostic {
			return storedDiagnostic{Component: storedDiagnosticComponent(value.Component), Code: value.Code}
		}),
	}
}

func (s storedDeclaration) declaration() plugin.Declaration {
	return plugin.Declaration{
		Label:    plugin.Label(s.storedLabel),
		Assets:   convertEach(s.Assets, func(v storedAsset) plugin.Asset { return plugin.Asset(v) }),
		Isolated: s.Isolated,
		Name:     s.Name,
		Version:  s.Version,
		Servers: convertEach(s.Servers, func(value storedServer) plugin.Server {
			return plugin.Server{
				Name: value.Name, Runtime: value.Runtime, Entry: value.Entry, ReceiptDatabase: value.ReceiptDatabase, Args: value.Args, OnDemand: value.OnDemand,
				Targets: convertEach(value.Targets, func(value storedTarget) plugin.Target { return plugin.Target(value) }),
			}
		}),
		Contributions: convertEach(s.Contributions, func(value storedContribution) plugin.Contribution {
			return plugin.Contribution{
				ModelProviders: value.ModelProviders, Background: value.Background, AfterRun: value.AfterRun, ID: value.ID, Server: value.Server,
				Contract: value.Contract,
				Requires: convertEach(value.Requires, func(value storedRequirement) plugin.Requirement { return plugin.Requirement(value) }),
			}
		}),
		Points:        convertEach(s.Points, func(value storedPoint) plugin.Point { return plugin.Point(value) }),
		PointValues:   convertEach(s.PointValues, func(value storedPointValue) plugin.PointValue { return plugin.PointValue(value) }),
		Components:    convertEach(s.Components, storedComponent.component),
		TerminalViews: convertEach(s.TerminalViews, storedTerminalView.view),
		Inputs: convertEach(s.Inputs, func(value storedInput) plugin.Input {
			return plugin.Input{Label: plugin.Label(value.storedLabel), ID: value.ID, Secret: value.Secret, Required: value.Required, Server: value.Server, Key: value.Key}
		}),
		Themes: convertEach(s.Themes, func(value storedTheme) plugin.Theme {
			return plugin.Theme{ID: value.ID, Title: value.Title, Scheme: value.Scheme, Colors: plugin.ThemeColors(value.Colors)}
		}),
		Locales: convertEach(s.Locales, func(value storedLocale) plugin.Locale { return plugin.Locale(value) }),
		Skills:  convertEach(s.Skills, func(value storedSkill) plugin.Skill { return plugin.Skill(value) }),
		Diagnostics: convertEach(s.Diagnostics, func(value storedDiagnostic) plugin.Diagnostic {
			return plugin.Diagnostic{Component: plugin.Component(value.Component), Code: value.Code}
		}),
	}
}

func storeComponent(component plugin.ClientComponent) storedComponent {
	stored := storedComponent{
		RuntimeProfile: component.Module.Profile, LocalModules: component.Module.Local, SharedModules: component.Module.Shared,
		ToolCategory: component.ToolCategory, TargetView: component.TargetView, ID: component.ID, Title: component.Title,
		LocalizedTitles: component.LocalizedTitles, Scope: component.Scope, Placement: component.Placement, Entry: component.Entry,
		Export: component.Export, Contribution: component.Contribution, Material: component.Material, SettingsIntent: component.SettingsIntent, Resources: component.Resources, InlineResult: component.InlineResult,
	}
	if component.Selector != nil {
		selector := storedRendererSelector(*component.Selector)
		stored.Selector = &selector
	}
	return stored
}

func (s storedComponent) component() plugin.ClientComponent {
	component := plugin.ClientComponent{
		Module:       plugin.ComponentModule{Profile: s.RuntimeProfile, Local: s.LocalModules, Shared: s.SharedModules},
		ToolCategory: s.ToolCategory, TargetView: s.TargetView, ID: s.ID, Title: s.Title,
		LocalizedTitles: s.LocalizedTitles, Scope: s.Scope, Placement: s.Placement, Entry: s.Entry,
		Export: s.Export, Contribution: s.Contribution, Material: s.Material, SettingsIntent: s.SettingsIntent, Resources: s.Resources, InlineResult: s.InlineResult,
	}
	if s.Selector != nil {
		selector := plugin.RendererSelector(*s.Selector)
		component.Selector = &selector
	}
	return component
}

func storeTerminalView(view plugin.TerminalView) storedTerminalView {
	var list *storedTerminalList
	if view.List != nil {
		list = &storedTerminalList{
			Method: view.List.Method, Input: convertEach(view.List.Input, storeInputBinding), Rows: view.List.Rows, Key: view.List.Key, Refresh: view.List.Refresh,
			Summary: convertEach(view.List.Summary, func(value plugin.TerminalColumn) storedTerminalColumn { return storedTerminalColumn(value) }),
			Columns: convertEach(view.List.Columns, func(value plugin.TerminalColumn) storedTerminalColumn { return storedTerminalColumn(value) }),
		}
		if view.List.Paging != nil {
			list.Paging = new(storedTerminalPaging(*view.List.Paging))
		}
	}
	return storedTerminalView{
		ID: view.ID, Title: view.Title, Contribution: view.Contribution, HostAction: view.HostAction, List: list,
		Actions: convertEach(view.Actions, func(action plugin.TerminalAction) storedTerminalAction {
			return storedTerminalAction{ID: action.ID, Title: action.Title, Method: action.Method, Target: action.Target, Confirm: action.Confirm, Input: convertEach(action.Input, storeInputBinding)}
		}),
	}
}

func (s storedTerminalView) view() plugin.TerminalView {
	var list *plugin.TerminalList
	if s.List != nil {
		list = &plugin.TerminalList{
			Method: s.List.Method, Input: convertEach(s.List.Input, storedInputBinding.binding), Rows: s.List.Rows, Key: s.List.Key, Refresh: s.List.Refresh,
			Summary: convertEach(s.List.Summary, func(value storedTerminalColumn) plugin.TerminalColumn { return plugin.TerminalColumn(value) }),
			Columns: convertEach(s.List.Columns, func(value storedTerminalColumn) plugin.TerminalColumn { return plugin.TerminalColumn(value) }),
		}
		if s.List.Paging != nil {
			list.Paging = new(plugin.TerminalPaging(*s.List.Paging))
		}
	}
	return plugin.TerminalView{
		ID: s.ID, Title: s.Title, Contribution: s.Contribution, HostAction: s.HostAction, List: list,
		Actions: convertEach(s.Actions, func(action storedTerminalAction) plugin.TerminalAction {
			return plugin.TerminalAction{ID: action.ID, Title: action.Title, Method: action.Method, Target: action.Target, Confirm: action.Confirm, Input: convertEach(action.Input, storedInputBinding.binding)}
		}),
	}
}

func storeInputBinding(binding plugin.InputBinding) storedInputBinding {
	return storedInputBinding{Path: binding.Path, Value: storeBinding(binding.Value)}
}

func (s storedInputBinding) binding() plugin.InputBinding {
	return plugin.InputBinding{Path: s.Path, Value: s.Value.binding()}
}

func storeBinding(binding plugin.Binding) storedBinding {
	stored := storedBinding{Source: binding.Source, Field: binding.Field, Context: binding.Context}
	if len(binding.Literal.Bytes()) != 0 {
		stored.Literal = &binding.Literal
	}
	if binding.Form != nil {
		form := storedFormField{Title: binding.Form.Title, Kind: binding.Form.Kind, Options: binding.Form.Options}
		if binding.Form.Default != nil {
			value := storeBinding(*binding.Form.Default)
			form.Default = &value
		}
		stored.Form = &form
	}
	return stored
}

func (s storedBinding) binding() plugin.Binding {
	binding := plugin.Binding{Source: s.Source, Field: s.Field, Context: s.Context}
	if s.Literal != nil {
		binding.Literal = *s.Literal
	}
	if s.Form != nil {
		form := plugin.FormField{Title: s.Form.Title, Kind: s.Form.Kind, Options: s.Form.Options}
		if s.Form.Default != nil {
			value := s.Form.Default.binding()
			form.Default = &value
		}
		binding.Form = &form
	}
	return binding
}
