package plugin

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/flame/sdk/go/plugin/process"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	skillspec "github.com/Tangerg/scope/skills"
)

var themeColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func ThemeColorPattern() string { return themeColor.String() }

const (
	maxInputs      = 64
	maxThemes      = 32
	maxDiagnostics = 1024
)

// Input is a setting that the backend reads from the variable Key.
type Input struct {
	Label    Label
	ID       string
	Secret   bool
	Required bool
	Key      string
}

type Theme struct {
	ID     string
	Title  string
	Scheme ThemeScheme
	Colors ThemeColors
}

type ThemeColors struct {
	Background string
	Foreground string
	Accent     string
	Muted      string
	Border     string
}

func (c ThemeColors) validate() error {
	for _, color := range []struct{ name, value string }{
		{"background", c.Background}, {"foreground", c.Foreground},
		{"accent", c.Accent}, {"muted", c.Muted}, {"border", c.Border},
	} {
		if color.value != "" && !themeColor.MatchString(color.value) {
			return fmt.Errorf("color %q", color.name)
		}
	}
	return nil
}

type Skill struct {
	Name        string
	Description string
}

type Asset struct {
	Path        string
	ComponentID string
	Purpose     string
	Bytes       int64
	Digest      framevalue.Digest
}

type Declaration struct {
	Assets        []Asset
	Isolated      bool
	Name          string
	Version       string
	Label         Label
	Backend       *Backend
	Contributions []Contribution
	Points        []Point
	PointValues   []PointValue
	Components    []ClientComponent
	TerminalViews []TerminalView
	Inputs        []Input
	Themes        []Theme
	Locales       []Locale
	Skills        []Skill
	Diagnostics   []Diagnostic
}

func (d Declaration) clone() Declaration {
	d.Label = d.Label.clone()
	d.Assets = slices.Clone(d.Assets)
	d.Points = slices.Clone(d.Points)
	d.PointValues = slices.Clone(d.PointValues)
	d.Components = slices.Clone(d.Components)
	for i := range d.Components {
		d.Components[i] = d.Components[i].clone()
	}
	if d.Backend != nil {
		d.Backend = new(d.Backend.clone())
	}
	d.Contributions = slices.Clone(d.Contributions)
	for index := range d.Contributions {
		d.Contributions[index] = d.Contributions[index].clone()
	}
	d.TerminalViews = slices.Clone(d.TerminalViews)
	for index := range d.TerminalViews {
		d.TerminalViews[index] = d.TerminalViews[index].clone()
	}
	d.Inputs = slices.Clone(d.Inputs)
	for index := range d.Inputs {
		d.Inputs[index].Label = d.Inputs[index].Label.clone()
	}
	d.Themes = slices.Clone(d.Themes)
	d.Locales = slices.Clone(d.Locales)
	d.Skills = slices.Clone(d.Skills)
	d.Diagnostics = slices.Clone(d.Diagnostics)
	return d
}

type Release struct {
	digest      framevalue.Digest
	declaration Declaration
}

func admitEach[T any](values []T, admit func(T) error) error {
	for _, value := range values {
		if err := admit(value); err != nil {
			return err
		}
	}
	return nil
}

func NewRelease(digest framevalue.Digest, declaration Declaration) (Release, error) {
	builder, err := NewBuilder(declaration.Name, declaration.Version)
	if err != nil {
		return Release{}, err
	}
	if err := builder.AdmitLabel(declaration.Label); err != nil {
		return Release{}, err
	}
	if declaration.Isolated {
		builder.RequireIsolation()
	}
	if declaration.Backend != nil {
		if err := builder.AdmitBackend(*declaration.Backend); err != nil {
			return Release{}, err
		}
	}
	// Later entries resolve earlier ones: a terminal view names a contribution,
	// which the backend serves.
	for _, admit := range []func() error{
		func() error { return admitEach(declaration.Contributions, builder.AdmitContribution) },
		func() error { return admitEach(declaration.Points, builder.AdmitPoint) },
		func() error { return admitEach(declaration.PointValues, builder.AdmitPointValue) },
		func() error { return admitEach(declaration.Components, builder.AdmitComponent) },
		func() error { return admitEach(declaration.TerminalViews, builder.AdmitTerminalView) },
		func() error { return admitEach(declaration.Inputs, builder.AdmitInput) },
		func() error { return admitEach(declaration.Themes, builder.AdmitTheme) },
		func() error { return admitEach(declaration.Locales, builder.AdmitLocale) },
		func() error { return admitEach(declaration.Skills, builder.AdmitSkill) },
	} {
		if err := admit(); err != nil {
			return Release{}, err
		}
	}
	for _, diagnostic := range declaration.Diagnostics {
		builder.Report(diagnostic)
	}
	builder.declaration.Assets = slices.Clone(declaration.Assets)
	return builder.Release(digest)
}

func (r Release) Digest() framevalue.Digest { return r.digest }
func (r Release) Name() string              { return r.declaration.Name }
func (r Release) Version() string           { return r.declaration.Version }

func (r Release) Declaration() Declaration { return r.declaration.clone() }

func (r Release) Isolated() bool { return r.declaration.Isolated }
func (r Release) Label() Label   { return r.declaration.Label.clone().Titled(r.declaration.Name) }

func (r Release) Asset(component ContributionID, path string) (Asset, bool) {
	index := slices.IndexFunc(r.declaration.Assets, func(asset Asset) bool {
		return asset.Path == path && asset.ComponentID == component.String()
	})
	if index < 0 {
		return Asset{}, false
	}
	return r.declaration.Assets[index], true
}

func (r Release) input(id string) (Input, bool) {
	index := slices.IndexFunc(r.declaration.Inputs, func(input Input) bool { return input.ID == id })
	if index < 0 {
		return Input{}, false
	}
	return r.declaration.Inputs[index], true
}

func (r Release) declaresSkill(name string) bool {
	return slices.ContainsFunc(r.declaration.Skills, func(skill Skill) bool { return skill.Name == name })
}

type Builder struct {
	declaration Declaration
	variables   map[string]bool
}

func NewBuilder(name, version string) (*Builder, error) {
	if !packagefile.ValidName(name) {
		return nil, fmt.Errorf("%w: package name", ErrInvalid)
	}
	return &Builder{declaration: Declaration{Name: name, Version: version}, variables: map[string]bool{}}, nil
}

func (b *Builder) RequireIsolation() { b.declaration.Isolated = true }

func (b *Builder) Label() Label { return b.release().Label() }

func (b *Builder) AdmitLabel(label Label) error {
	if !label.valid() {
		return refuse(DiagnosticInvalidDeclaration, "package label")
	}
	b.declaration.Label = label.clone()
	return nil
}

func (b *Builder) Report(diagnostic Diagnostic) {
	b.declaration.Diagnostics = append(b.declaration.Diagnostics, diagnostic)
}

func (b *Builder) AdmitInput(input Input) error {
	if len(b.declaration.Inputs) >= maxInputs {
		return refuse(DiagnosticComponentLimit, "input capacity")
	}
	if _, found := b.release().input(input.ID); found || !identity.ValidDeclarationID(input.ID) {
		return refuse(DiagnosticInvalidDeclaration, "input identity %q", input.ID)
	}
	if b.declaration.Backend == nil {
		return refuse(DiagnosticInvalidDependencies, "input %q has no backend that reads it", input.ID)
	}
	if !input.Label.valid() {
		return refuse(DiagnosticInvalidDeclaration, "input %q label", input.ID)
	}
	variable, err := input.variable(b.declaration.Backend.Runtime)
	if err != nil {
		return err
	}
	if b.variables[variable] {
		return refuse(DiagnosticInvalidDeclaration, "input %q sets a variable that another one sets", input.ID)
	}
	b.variables[variable] = true
	input.Label = input.Label.clone()
	b.declaration.Inputs = append(b.declaration.Inputs, input)
	return nil
}

func (b *Builder) AdmitTheme(theme Theme) error {
	if len(b.declaration.Themes) >= maxThemes {
		return refuse(DiagnosticComponentLimit, "theme capacity")
	}
	duplicate := slices.ContainsFunc(b.declaration.Themes, func(existing Theme) bool { return existing.ID == theme.ID })
	if duplicate || !identity.ValidDeclarationID(theme.ID) {
		return refuse(DiagnosticInvalidDeclaration, "theme identity %q", theme.ID)
	}
	if !validTitle(theme.Title) {
		return refuse(DiagnosticInvalidDeclaration, "theme %q title", theme.ID)
	}
	if theme.Scheme != ThemeDark && theme.Scheme != ThemeLight {
		return refuse(DiagnosticInvalidDeclaration, "theme %q scheme", theme.ID)
	}
	if err := theme.Colors.validate(); err != nil {
		return refuse(DiagnosticInvalidDeclaration, "theme %q %v", theme.ID, err)
	}
	b.declaration.Themes = append(b.declaration.Themes, theme)
	return nil
}

func (b *Builder) AdmitSkill(skill Skill) error {
	if len(b.declaration.Skills) >= skills.MaxSkillsPerSource {
		return refuse(DiagnosticComponentLimit, "skill capacity")
	}
	if err := (skillspec.Summary{Name: skill.Name, Description: skill.Description}).Validate(); err != nil {
		return &Refusal{Code: DiagnosticInvalidDeclaration, cause: fmt.Errorf("%w: skill metadata: %w", ErrInvalid, err)}
	}
	if b.release().declaresSkill(skill.Name) {
		return refuse(DiagnosticInvalidDeclaration, "duplicate skill %q", skill.Name)
	}
	b.declaration.Skills = append(b.declaration.Skills, skill)
	return nil
}

func (b *Builder) Release(digest framevalue.Digest) (Release, error) {
	if err := digest.Validate(); err != nil {
		return Release{}, fmt.Errorf("%w: release digest: %w", ErrInvalid, err)
	}
	declaration, err := b.Declaration()
	if err != nil {
		return Release{}, err
	}
	for _, component := range declaration.Components {
		if component.Module.Profile == "" {
			return Release{}, fmt.Errorf("%w: component %q has no admitted module profile", ErrInvalid, component.ID)
		}
	}
	if declaration.Backend != nil && len(declaration.Backend.Targets) == 0 {
		return Release{}, fmt.Errorf("%w: the backend has no process entry", ErrInvalid)
	}
	return Release{digest: digest, declaration: declaration}, nil
}

func (b *Builder) Declaration() (Declaration, error) {
	if b.declaration.Isolated {
		if err := b.declaration.validateIsolation(); err != nil {
			return Declaration{}, err
		}
	}
	if len(b.declaration.Diagnostics) > maxDiagnostics {
		return Declaration{}, fmt.Errorf("%w: diagnostic capacity", ErrInvalid)
	}
	for index, diagnostic := range b.declaration.Diagnostics {
		if err := diagnostic.Validate(); err != nil {
			return Declaration{}, fmt.Errorf("diagnostic %d: %w", index, err)
		}
	}
	for _, component := range b.declaration.Components {
		if component.TargetView != "" && !slices.ContainsFunc(b.declaration.Components, func(view ClientComponent) bool {
			return view.ID.String() == component.TargetView && view.Placement == extension.ComponentPlacementWorkspaceView && view.Scope == extension.ComponentScopeWorkspace
		}) {
			return Declaration{}, refuse(DiagnosticInvalidDependencies, "workspace action %q targets an unavailable workspace view %q", component.ID, component.TargetView)
		}
	}
	return b.declaration.clone(), nil
}

func (b *Builder) release() Release { return Release{declaration: b.declaration} }

func (i Input) takesSameValue(other Input) bool {
	return i.ID == other.ID && i.Secret == other.Secret && i.Key == other.Key
}

// variable names what the input sets. Some hosts ignore the case of a variable.
func (i Input) variable(runtime BackendRuntime) (string, error) {
	if err := mcpserver.ValidateEnvironment(map[string]string{i.Key: ""}); err != nil {
		return "", &Refusal{Code: DiagnosticInvalidDeclaration, cause: fmt.Errorf("input %q: %w", i.ID, err)}
	}
	key := strings.ToUpper(i.Key)
	switch key {
	case process.NameVariable, process.RootVariable, process.DataVariable:
		return "", refuse(DiagnosticInvalidDeclaration, "input %q replaces what Runtime tells the plugin", i.ID)
	case "NODE_OPTIONS", "NODE_PATH", "NODE_REPL_EXTERNAL_MODULE":
		if runtime == Node {
			return "", refuse(DiagnosticInvalidDependencies, "input %q replaces managed node launch policy", i.ID)
		}
	}
	return key, nil
}
