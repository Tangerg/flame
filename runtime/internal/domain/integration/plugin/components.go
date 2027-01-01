package plugin

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var componentExport = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`)

// ClientComponent is a part of the graphical client that a plugin supplies.
type ClientComponent struct {
	ID              ContributionID               `json:"id"`
	Title           string                       `json:"title"`
	LocalizedTitles map[string]string            `json:"localizedTitles,omitzero"`
	Scope           extension.ComponentScope     `json:"scope"`
	Placement       extension.ComponentPlacement `json:"placement"`
	Entry           string                       `json:"entry"`
	Export          string                       `json:"export"`
	// Contribution is the one that the component calls.
	Contribution ContributionID                `json:"contribution,omitzero"`
	Resources    []extension.ComponentResource `json:"resources,omitzero"`

	// Each of these has a meaning in certain placements only.
	Selector       *RendererSelector    `json:"selector,omitzero"`
	Material       string               `json:"material,omitzero"`
	ToolCategory   builtin.ToolCategory `json:"toolCategory,omitzero"`
	SettingsIntent string               `json:"settingsIntent,omitzero"`
	TargetView     ContributionID       `json:"targetView,omitzero"`
	InlineResult   bool                 `json:"inlineResult,omitzero"`
}

func (c ClientComponent) clone() ClientComponent {
	c.LocalizedTitles = maps.Clone(c.LocalizedTitles)
	c.Resources = slices.Clone(c.Resources)
	if c.Selector != nil {
		c.Selector = new(*c.Selector)
	}
	return c
}

// A placement is a place that the host gives to components.
type placement struct {
	// scopes of the component. Without one it can have any.
	scopes []extension.ComponentScope
	// selectors, of which the component needs one.
	selectors []extension.RendererSelectorKind
	// members that have a meaning in this place.
	members []string
}

var (
	clientScope       = []extension.ComponentScope{extension.ComponentScopeClient}
	sessionScope      = []extension.ComponentScope{extension.ComponentScopeSession}
	workspaceScope    = []extension.ComponentScope{extension.ComponentScopeWorkspace}
	installationScope = []extension.ComponentScope{extension.ComponentScopeInstallation}
)

var placements = map[extension.ComponentPlacement]placement{
	extension.ComponentPlacementExport: {},
	extension.ComponentPlacementWorkspaceView: {
		scopes:  slices.Concat(clientScope, sessionScope, workspaceScope, installationScope),
		members: []string{"material", "toolCategory"},
	},
	extension.ComponentPlacementSettingsPane: {
		scopes:  slices.Concat(clientScope, workspaceScope, installationScope),
		members: []string{"settingsIntent"},
	},
	extension.ComponentPlacementWorkspaceChangesAction: {scopes: workspaceScope, members: []string{"targetView"}},
	extension.ComponentPlacementProjectView:            {scopes: clientScope},
	extension.ComponentPlacementSessionSummary:         {scopes: clientScope},
	extension.ComponentPlacementSharedClientEffect:     {scopes: clientScope},
	extension.ComponentPlacementClientEffect:           {scopes: clientScope},
	extension.ComponentPlacementComposerStatus:         {scopes: sessionScope},
	extension.ComponentPlacementComposerToolbar:        {scopes: slices.Concat(clientScope, sessionScope)},
	extension.ComponentPlacementGoalEditor:             {scopes: sessionScope},
	extension.ComponentPlacementTranscriptRail:         {scopes: sessionScope},
	extension.ComponentPlacementTranscriptSearch:       {scopes: sessionScope},
	extension.ComponentPlacementMessageAction:          {scopes: sessionScope},
	extension.ComponentPlacementSessionAction:          {scopes: sessionScope},
	extension.ComponentPlacementCustomThemeEditor:      {scopes: installationScope},
	extension.ComponentPlacementAssistantBlockRenderer: {
		scopes:    sessionScope,
		selectors: []extension.RendererSelectorKind{extension.RendererMarkdownFence},
	},
	extension.ComponentPlacementFileRenderer: {
		scopes:    []extension.ComponentScope{extension.ComponentScopeFile},
		selectors: []extension.RendererSelectorKind{extension.RendererFileExtension},
	},
	extension.ComponentPlacementToolResultRenderer: {
		scopes:    []extension.ComponentScope{extension.ComponentScopeToolResult},
		selectors: []extension.RendererSelectorKind{extension.RendererBuiltInTool, extension.RendererPluginTool, extension.RendererResultShape},
		members:   []string{"inlineResult"},
	},
}

func (c ClientComponent) name() string { return c.ID.String() }

func (d *Declaration) admitComponent(c *ClientComponent) error {
	if err := validateDeclarationID(c.name()); err != nil {
		return err
	}
	if err := validateTitle(c.Title); err != nil {
		return err
	}
	if err := validateTranslations("title", c.LocalizedTitles, validateTitle); err != nil {
		return err
	}
	if err := validateEntry(c.Entry, ".js"); err != nil {
		return err
	}
	if !componentExport.MatchString(c.Export) {
		return fmt.Errorf("the export %q does not match %s", c.Export, componentExport)
	}
	if _, declared := d.contribution(c.Contribution); !declared && c.Contribution != "" {
		return fmt.Errorf("the plugin has no contribution %q", c.Contribution)
	}
	if err := c.validatePlacement(); err != nil {
		return err
	}
	if err := d.admitPlacementMembers(c); err != nil {
		return err
	}
	return c.validateResources()
}

func (c ClientComponent) validatePlacement() error {
	place, found := placements[c.Placement]
	if !found {
		return fmt.Errorf("unknown placement %q", c.Placement)
	}
	if !known(c.Scope) {
		return fmt.Errorf("unknown scope %q", c.Scope)
	}
	if place.scopes != nil && !slices.Contains(place.scopes, c.Scope) {
		return fmt.Errorf("the placement %s needs the scope %s", c.Placement, alternatives(place.scopes))
	}
	switch {
	case place.selectors == nil && c.Selector != nil:
		return fmt.Errorf("the placement %s takes no selector", c.Placement)
	case place.selectors != nil && (c.Selector == nil || !slices.Contains(place.selectors, c.Selector.Kind)):
		return fmt.Errorf("the placement %s needs a selector of the kind %s", c.Placement, alternatives(place.selectors))
	}
	for _, member := range []struct {
		name  string
		given bool
	}{
		{"material", c.Material != ""}, {"toolCategory", c.ToolCategory != ""}, {"settingsIntent", c.SettingsIntent != ""},
		{"targetView", c.TargetView != ""}, {"inlineResult", c.InlineResult},
	} {
		if member.given && !slices.Contains(place.members, member.name) {
			return fmt.Errorf("the placement %s takes no %s", c.Placement, member.name)
		}
	}
	return nil
}

func (d *Declaration) admitPlacementMembers(c *ClientComponent) error {
	if c.Selector != nil {
		if err := c.Selector.validate(); err != nil {
			return err
		}
		if c.Selector.Kind == extension.RendererPluginTool && d.Backend == nil {
			return fmt.Errorf("the plugin has no backend that offers the tool %q", c.Selector.Name)
		}
		if c.InlineResult && c.Selector.Kind == extension.RendererResultShape {
			return errors.New("inlineResult needs a selector that names a tool")
		}
	}
	for _, id := range []string{c.Material, c.SettingsIntent} {
		if id != "" && !identity.ValidDeclarationID(id) {
			return fmt.Errorf("%q does not match %s", id, identity.DeclarationIDPattern)
		}
	}
	if c.ToolCategory != "" && !known(c.ToolCategory) {
		return fmt.Errorf("unknown toolCategory %q", c.ToolCategory)
	}
	if c.Placement == extension.ComponentPlacementWorkspaceChangesAction && !slices.ContainsFunc(d.Components, func(view ClientComponent) bool {
		return view.ID == c.TargetView && view.Placement == extension.ComponentPlacementWorkspaceView && view.Scope == extension.ComponentScopeWorkspace
	}) {
		return errors.New("its targetView names no workspaceView with the scope workspace")
	}
	return nil
}

func (c ClientComponent) validateResources() error {
	if (c.Scope == extension.ComponentScopeWorkspace) != (len(c.Resources) > 0) {
		return errors.New("a component names resources exactly if it has the scope workspace")
	}
	for index, resource := range c.Resources {
		if !known(resource) {
			return fmt.Errorf("unknown resource %q", resource)
		}
		if slices.Contains(c.Resources[:index], resource) {
			return fmt.Errorf("the resource %q is named twice", resource)
		}
		if resource != extension.ResourceChanges && c.Placement != extension.ComponentPlacementWorkspaceView {
			return fmt.Errorf("the placement %s cannot have the resource %q", c.Placement, resource)
		}
	}
	return nil
}

func alternatives[T ~string](values []T) string {
	texts := make([]string, len(values))
	for index, value := range values {
		texts[index] = string(value)
	}
	return strings.Join(texts, " or ")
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
