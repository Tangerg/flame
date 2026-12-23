package plugin

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var componentExport = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`)

type ComponentModule struct {
	Profile       string
	Local, Shared []string
}

type ClientComponent struct {
	Module       ComponentModule
	ToolCategory builtin.ToolCategory
	TargetView   string

	Selector        *RendererSelector
	ID              ContributionID
	Title           string
	LocalizedTitles map[string]string
	Scope           extension.ComponentScope
	Placement       extension.ComponentPlacement
	Entry           string
	Export          string
	Contribution    ContributionID
	Material        string
	SettingsIntent  string
	Resources       []extension.ComponentResource
	InlineResult    bool
}

type componentPlacement struct {
	scopes    []extension.ComponentScope
	selectors []extension.RendererSelectorKind
	material  bool
	refusal   string
}

var componentPlacements = map[extension.ComponentPlacement]componentPlacement{
	extension.ComponentPlacementExport: {
		refusal: "exported component cannot declare host placement metadata",
	},
	extension.ComponentPlacementWorkspaceView: {
		scopes: []extension.ComponentScope{
			extension.ComponentScopeInstallation, extension.ComponentScopeWorkspace,
			extension.ComponentScopeSession, extension.ComponentScopeClient,
		},
		material: true,
		refusal:  "workspace component has a renderer target",
	},
	extension.ComponentPlacementProjectView: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeClient},
		refusal: "project view requires client context without renderer metadata",
	},
	extension.ComponentPlacementSettingsPane: {
		scopes: []extension.ComponentScope{
			extension.ComponentScopeClient, extension.ComponentScopeWorkspace, extension.ComponentScopeInstallation,
		},
		material: true,
		refusal:  "settings component requires client, workspace or installation context",
	},
	extension.ComponentPlacementWorkspaceChangesAction: {scopes: []extension.ComponentScope{extension.ComponentScopeWorkspace}, refusal: "workspace changes action requires workspace context"},
	extension.ComponentPlacementSessionSummary:         {scopes: []extension.ComponentScope{extension.ComponentScopeClient}, refusal: "session summary requires client context"},
	extension.ComponentPlacementSharedClientEffect:     {scopes: []extension.ComponentScope{extension.ComponentScopeClient}, refusal: "shared effect requires client context"},
	extension.ComponentPlacementClientEffect: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeClient},
		refusal: "client effect requires client context without view metadata",
	},
	extension.ComponentPlacementComposerStatus: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeSession},
		refusal: "composer status requires session context",
	},
	extension.ComponentPlacementGoalEditor: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeSession},
		refusal: "goal editor requires session context",
	},
	extension.ComponentPlacementTranscriptRail: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeSession},
		refusal: "transcript rail requires session context",
	},
	extension.ComponentPlacementTranscriptSearch: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeSession},
		refusal: "transcript search requires session context",
	},
	extension.ComponentPlacementCustomThemeEditor: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeInstallation},
		refusal: "custom theme editor requires installation context",
	},
	extension.ComponentPlacementMessageAction: {scopes: []extension.ComponentScope{extension.ComponentScopeSession}, refusal: "message action requires captured session context"},
	extension.ComponentPlacementSessionAction: {
		scopes:  []extension.ComponentScope{extension.ComponentScopeSession},
		refusal: "session action requires session context",
	},
	extension.ComponentPlacementAssistantBlockRenderer: {
		scopes:    []extension.ComponentScope{extension.ComponentScopeSession},
		selectors: []extension.RendererSelectorKind{extension.RendererMarkdownFence},
		refusal:   "assistant block renderer requires session context and an exact Markdown fence selector",
	},
	extension.ComponentPlacementFileRenderer: {
		scopes:    []extension.ComponentScope{extension.ComponentScopeFile},
		selectors: []extension.RendererSelectorKind{extension.RendererFileExtension},
		refusal:   "file component requires an exact extension selector",
	},
	extension.ComponentPlacementToolResultRenderer: {
		scopes:    []extension.ComponentScope{extension.ComponentScopeToolResult},
		selectors: []extension.RendererSelectorKind{extension.RendererBuiltInTool, extension.RendererMCPTool, extension.RendererResultShape},
		refusal:   "tool result component requires an exact selector",
	},
}

func (p componentPlacement) admits(value ClientComponent) bool {
	if p.scopes != nil && !slices.Contains(p.scopes, value.Scope) {
		return false
	}
	if value.Material != "" && !p.material {
		return false
	}
	if value.Selector == nil {
		return len(p.selectors) == 0
	}
	return slices.Contains(p.selectors, value.Selector.Kind) && value.Selector.exact()
}

func (c ClientComponent) validate() error {
	if err := c.ID.Validate(); err != nil {
		return err
	}
	if c.Contribution != "" {
		if err := c.Contribution.Validate(); err != nil {
			return err
		}
	}
	if (c.Scope == extension.ComponentScopeWorkspace) != (len(c.Resources) > 0) {
		return refuse(DiagnosticInvalidDeclaration, "only workspace components require resource grants")
	}
	for index, resource := range c.Resources {
		if slices.Contains(c.Resources[:index], resource) {
			return refuse(DiagnosticInvalidDeclaration, "duplicate component resource %q", resource)
		}
		switch resource {
		case extension.ResourceChanges:
		case extension.ResourceFiles, extension.ResourceRepositories, extension.ResourceTasks, extension.ResourceTaskSessions:
			if c.Placement != extension.ComponentPlacementWorkspaceView {
				return refuse(DiagnosticInvalidDeclaration, "resource %q requires a workspace view", resource)
			}
		default:
			return refuse(DiagnosticInvalidDeclaration, "unsupported component resource %q", resource)
		}
	}
	if err := c.validatePresentation(); err != nil {
		return err
	}
	if !ValidResourcePath(c.Entry) || !strings.HasPrefix(c.Entry, Namespace+"/") || !strings.HasSuffix(c.Entry, ".js") || !componentExport.MatchString(c.Export) {
		return refuse(DiagnosticInvalidDeclaration, "invalid component %q entry", c.ID)
	}
	placement, known := componentPlacements[c.Placement]
	if !known {
		return refuse(DiagnosticInvalidDeclaration, "unsupported component placement")
	}
	if !placement.admits(c) {
		return refuse(DiagnosticInvalidDeclaration, "%s", placement.refusal)
	}
	if c.Material != "" && !identity.ValidDeclarationID(c.Material) {
		return refuse(DiagnosticInvalidDeclaration, "invalid component material %q", c.Material)
	}
	return nil
}

func (b *Builder) AdmitComponent(value ClientComponent) error {
	if err := value.validate(); err != nil {
		return err
	}
	if slices.ContainsFunc(b.declaration.Components, func(current ClientComponent) bool { return current.ID == value.ID }) {
		return refuse(DiagnosticInvalidDeclaration, "duplicate component %q", value.ID)
	}
	if s := value.Selector; s != nil && s.Kind == extension.RendererMCPTool {
		if _, found := b.release().Server(s.Server); !found {
			return refuse(DiagnosticInvalidDependencies, "component %q has no declared server %q", value.ID, s.Server)
		}
	}
	if value.Contribution != "" && !slices.ContainsFunc(b.declaration.Contributions, func(current Contribution) bool { return current.ID == value.Contribution }) {
		return refuse(DiagnosticInvalidDependencies, "component %q has no declared callable contribution", value.ID)
	}
	b.declaration.Components = append(b.declaration.Components, value.clone())
	return nil
}

func (i Installation) AuthorizeComponent(release Release, digest framevalue.Digest, id ContributionID) (ClientComponent, error) {
	if err := i.authorizePresentation(release, digest); err != nil {
		return ClientComponent{}, err
	}
	for _, value := range release.declaration.Components {
		if value.ID == id {
			return value.clone(), nil
		}
	}
	return ClientComponent{}, fmt.Errorf("%w: component %q", ErrNotFound, id)
}

func validComponentTitle(title string) bool {
	return title != "" && len(title) <= MaxPresentationTitleBytes && utf8.ValidString(title)
}

func (c ClientComponent) clone() ClientComponent {
	c.LocalizedTitles = maps.Clone(c.LocalizedTitles)
	c.Resources = slices.Clone(c.Resources)
	c.Module.Local = slices.Clone(c.Module.Local)
	c.Module.Shared = slices.Clone(c.Module.Shared)
	if c.Selector != nil {
		selector := *c.Selector
		c.Selector = &selector
	}
	return c
}

func (c ClientComponent) validatePresentation() error {
	if !validComponentTitle(c.Title) || !c.Scope.Valid() || len(c.LocalizedTitles) > maxLocales {
		return refuse(DiagnosticInvalidDeclaration, "invalid component %q", c.ID)
	}
	for tag, title := range c.LocalizedTitles {
		if !validTranslationTag(tag) || !validComponentTitle(title) {
			return refuse(DiagnosticInvalidDeclaration, "invalid localized title for component %q", c.ID)
		}
	}
	return c.validatePlacementFields()
}

func (c ClientComponent) validatePlacementFields() error {
	if c.SettingsIntent != "" && (c.Placement != extension.ComponentPlacementSettingsPane || !identity.ValidDeclarationID(c.SettingsIntent)) {
		return refuse(DiagnosticInvalidDeclaration, "invalid settings intent for component %q", c.ID)
	}
	if c.InlineResult && (c.Placement != extension.ComponentPlacementToolResultRenderer || c.Selector == nil || c.Selector.Kind == extension.RendererResultShape) {
		return refuse(DiagnosticInvalidDeclaration, "inline result requires an exact tool name selector for component %q", c.ID)
	}
	if c.ToolCategory != "" && (c.Placement != extension.ComponentPlacementWorkspaceView || !slices.Contains(c.ToolCategory.Values(), string(c.ToolCategory))) {
		return refuse(DiagnosticInvalidDeclaration, "invalid tool category for component %q", c.ID)
	}
	if (c.Placement == extension.ComponentPlacementWorkspaceChangesAction) != (c.TargetView != "") || (c.TargetView != "" && !identity.ValidDeclarationID(c.TargetView)) {
		return refuse(DiagnosticInvalidDeclaration, "invalid target view for component %q", c.ID)
	}
	return nil
}
