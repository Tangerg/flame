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
	maxServers     = 64
	maxInputs      = 64
	maxThemes      = 32
	maxDiagnostics = 1024
)

type BackendRuntime string

const (
	Native BackendRuntime = "native"
	Node   BackendRuntime = "node"
)

// Target is a host that a package was built for.
type Target struct {
	OS   string
	Arch string
}

type Server struct {
	Name            mcpserver.ServerName
	Runtime         BackendRuntime
	Entry           string
	ReceiptDatabase string
	Args            []string
	OnDemand        bool
	// Targets come from the release inventory. An authored declaration has none.
	Targets []Target
}

func (s Server) RunsOn(host Target) bool { return slices.Contains(s.Targets, host) }

type Input struct {
	Label    Label
	ID       string
	Secret   bool
	Required bool
	Server   mcpserver.ServerName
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
	Servers       []Server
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
	d.Servers = cloneServers(d.Servers)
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

func cloneServers(servers []Server) []Server {
	result := slices.Clone(servers)
	for index := range result {
		result[index] = result[index].clone()
	}
	return result
}

func (s Server) clone() Server {
	s.Args = slices.Clone(s.Args)
	s.Targets = slices.Clone(s.Targets)
	return s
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
	// Later entries resolve earlier ones: a terminal view names a contribution,
	// which names a server.
	for _, admit := range []func() error{
		func() error { return admitEach(declaration.Servers, builder.AdmitServer) },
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

func (r Release) Servers() []Server { return cloneServers(r.declaration.Servers) }

func (r Release) Server(name mcpserver.ServerName) (Server, bool) {
	index := slices.IndexFunc(r.declaration.Servers, func(server Server) bool { return server.Name == name })
	if index < 0 {
		return Server{}, false
	}
	return r.declaration.Servers[index].clone(), true
}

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
	bindings    map[inputSlot]bool
}

func NewBuilder(name, version string) (*Builder, error) {
	if !packagefile.ValidName(name) {
		return nil, fmt.Errorf("%w: package name", ErrInvalid)
	}
	return &Builder{declaration: Declaration{Name: name, Version: version}, bindings: map[inputSlot]bool{}}, nil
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

func (b *Builder) AdmitServer(server Server) error {
	if len(b.declaration.Servers) >= maxServers {
		return refuse(DiagnosticComponentLimit, "server capacity")
	}
	if _, found := b.release().Server(server.Name); found {
		return refuse(DiagnosticInvalidDeclaration, "duplicate server %q", server.Name.String())
	}
	if err := server.validate(); err != nil {
		return &Refusal{Code: DiagnosticInvalidDeclaration, cause: fmt.Errorf("server %q: %w", server.Name.String(), err)}
	}
	b.declaration.Servers = append(b.declaration.Servers, server.clone())
	return nil
}

func (b *Builder) DeferServer(name mcpserver.ServerName) error {
	for index := range b.declaration.Servers {
		server := &b.declaration.Servers[index]
		if server.Name != name {
			continue
		}
		if server.OnDemand {
			return refuse(DiagnosticInvalidDeclaration, "server %q is already on demand", name)
		}
		server.OnDemand = true
		return nil
	}
	return refuse(DiagnosticInvalidDependencies, "on-demand server %q is not declared", name)
}

func (b *Builder) AdmitInput(input Input) error {
	if len(b.declaration.Inputs) >= maxInputs {
		return refuse(DiagnosticComponentLimit, "input capacity")
	}
	release := b.release()
	if _, found := release.input(input.ID); found || !identity.ValidDeclarationID(input.ID) {
		return refuse(DiagnosticInvalidDeclaration, "input identity %q", input.ID)
	}
	server, found := release.Server(input.Server)
	if !found {
		return refuse(DiagnosticInvalidDependencies, "input %q references an unknown server", input.ID)
	}
	if !input.Label.valid() {
		return refuse(DiagnosticInvalidDeclaration, "input %q label", input.ID)
	}
	binding, err := input.binding(server)
	if err != nil {
		return err
	}
	if b.bindings[binding] {
		return refuse(DiagnosticInvalidDeclaration, "input %q duplicates a configuration binding", input.ID)
	}
	b.bindings[binding] = true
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
	for _, server := range declaration.Servers {
		if len(server.Targets) == 0 {
			return Release{}, fmt.Errorf("%w: backend %q has no process entry", ErrInvalid, server.Name.String())
		}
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

type inputSlot struct {
	server mcpserver.ServerName
	key    string
}

func (i Input) takesSameValue(other Input) bool {
	return i.ID == other.ID && i.Secret == other.Secret && i.Server == other.Server && i.Key == other.Key
}

func (i Input) binding(server Server) (inputSlot, error) {
	if err := mcpserver.ValidateEnvironment(map[string]string{i.Key: ""}); err != nil {
		return inputSlot{}, &Refusal{Code: DiagnosticInvalidDeclaration, cause: fmt.Errorf("input %q: %w", i.ID, err)}
	}
	key := strings.ToUpper(i.Key)
	switch key {
	case process.RootVariable, process.DataVariable, process.ReceiptDatabaseVariable:
		return inputSlot{}, refuse(DiagnosticInvalidDeclaration, "input %q replaces the plugin directory", i.ID)
	case "NODE_OPTIONS", "NODE_PATH", "NODE_REPL_EXTERNAL_MODULE":
		if server.Runtime == Node {
			return inputSlot{}, refuse(DiagnosticInvalidDependencies, "input %q replaces managed node launch policy", i.ID)
		}
	}
	return inputSlot{server: i.Server, key: key}, nil
}

func (s Server) validate() error {
	if err := s.Name.Validate(); err != nil {
		return fmt.Errorf("%w: local server identity: %w", ErrInvalid, err)
	}
	if !ValidResourcePath(s.Entry) {
		return fmt.Errorf("%w: backend entry must be a package resource", ErrInvalid)
	}
	if file := s.ReceiptDatabase; file != "" && (!ValidResourcePath(file) || strings.Contains(file, "/") || !strings.HasSuffix(file, ".db")) {
		return fmt.Errorf("%w: receipt database must be a local .db file name", ErrInvalid)
	}
	switch s.Runtime {
	case Native:
		if err := mcpserver.ValidateArguments(s.Args); err != nil {
			return fmt.Errorf("%w: backend arguments: %w", ErrInvalid, err)
		}
	case Node:
		if !strings.HasSuffix(s.Entry, ".mjs") || s.Args != nil {
			return fmt.Errorf("%w: managed node backend requires one ESM entry without arguments", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: unknown backend runtime %q", ErrInvalid, s.Runtime)
	}
	return nil
}
