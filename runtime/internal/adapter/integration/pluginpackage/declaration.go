package pluginpackage

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/frame/runtime/distribution"
	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// wireDeclaration is the document by which a package extends Flame. It names
// files where plugin.Declaration has their content.
type wireDeclaration struct {
	Protocol              string                   `json:"protocol"`
	Title                 string                   `json:"title,omitzero"`
	LocalizedTitles       map[string]string        `json:"localizedTitles,omitzero"`
	LocalizedDescriptions map[string]string        `json:"localizedDescriptions,omitzero"`
	Isolated              bool                     `json:"isolated,omitzero"`
	Backend               *plugin.Backend          `json:"backend,omitzero"`
	Contributions         []wireContribution       `json:"contributions,omitzero"`
	Points                []wirePoint              `json:"points,omitzero"`
	PointValues           []wirePointValue         `json:"pointValues,omitzero"`
	Components            []plugin.ClientComponent `json:"components,omitzero"`
	TerminalViews         []plugin.TerminalView    `json:"terminalViews,omitzero"`
	Inputs                []plugin.Input           `json:"inputs,omitzero"`
	Themes                []plugin.Theme           `json:"themes,omitzero"`
	Locales               []plugin.Locale          `json:"locales,omitzero"`
}

type wireContribution struct {
	ID       plugin.ContributionID `json:"id"`
	Contract string                `json:"contract"`
	// ModelProviders is a file with their identities.
	ModelProviders string            `json:"modelProviders,omitzero"`
	Background     bool              `json:"background,omitzero"`
	Requires       []wireRequirement `json:"requires,omitzero"`
}

type wireRequirement struct {
	ID       plugin.ContributionID `json:"id"`
	Contract string                `json:"contract"`
	Optional bool                  `json:"optional,omitzero"`
}

type wirePoint struct {
	ID       plugin.ContributionID `json:"id"`
	Contract string                `json:"contract"`
}

type wirePointValue struct {
	ID       plugin.ContributionID `json:"id"`
	Contract string                `json:"contract"`
	Value    framevalue.JSON       `json:"value"`
}

// contents is what a package brings, as this Runtime reads it.
type contents struct {
	declaration plugin.Declaration
	modules     map[plugin.ContributionID]plugin.ComponentModule
	omissions   plugin.Omissions
}

// readContents refuses a package with an error in its declaration as a whole.
func readContents(ctx context.Context, files packageFiles, hasQuery func(string) bool) (contents, error) {
	source, err := readAuthored(ctx, files)
	if err != nil {
		return contents{}, refused(ctx, err)
	}
	declared, err := source.resolve(ctx, files)
	if err != nil {
		return contents{}, refused(ctx, err)
	}
	result := contents{omissions: plugin.Omissions{Fields: source.manifest.UnknownFields}}
	declared.Skills, result.omissions.Skills, err = readSkills(ctx, files)
	if err != nil {
		return contents{}, err
	}
	result.declaration, err = declared.Admit()
	if err != nil {
		return contents{}, err
	}
	result.modules, err = readModules(ctx, files, result.declaration.Components)
	if err == nil {
		err = checkFiles(ctx, files, result.declaration)
	}
	if err == nil {
		err = checkHost(result.declaration, hasQuery)
	}
	return result, refused(ctx, err)
}

// refused turns what is wrong with a package into its refusal. That the host
// cannot read a file, or that nobody waits any more, is not wrong with it.
func refused(ctx context.Context, err error) error {
	if err == nil || errors.Is(err, errUnreadable) || frame.ContextError(ctx) != nil {
		return err
	}
	return plugin.Refuse(err)
}

func (a authored) resolve(ctx context.Context, files packageFiles) (plugin.Declaration, error) {
	source := a.declaration
	declaration := plugin.Declaration{
		Name: a.manifest.Name, Version: a.manifest.Version, Label: a.label(),
		Isolated: source.Isolated, Backend: source.Backend,
		Components: source.Components, TerminalViews: source.TerminalViews,
		Inputs: source.Inputs, Themes: source.Themes, Locales: source.Locales,
	}
	for _, authored := range source.Contributions {
		contribution, err := authored.resolve(ctx, files)
		if err != nil {
			return plugin.Declaration{}, fmt.Errorf("contribution %q: %w", authored.ID, err)
		}
		declaration.Contributions = append(declaration.Contributions, contribution)
	}
	for _, authored := range source.Points {
		contract, err := readContract(ctx, files, authored.Contract, plugincontract.ParsePoint)
		if err != nil {
			return plugin.Declaration{}, fmt.Errorf("point %q: %w", authored.ID, err)
		}
		declaration.Points = append(declaration.Points, plugin.Point{ID: authored.ID, Contract: contract})
	}
	for _, authored := range source.PointValues {
		contract, err := readContract(ctx, files, authored.Contract, plugincontract.ParsePoint)
		if err != nil {
			return plugin.Declaration{}, fmt.Errorf("point value %q: %w", authored.ID, err)
		}
		declaration.PointValues = append(declaration.PointValues, plugin.PointValue{ID: authored.ID, Contract: contract, Value: authored.Value})
	}
	return declaration, nil
}

func (w wireContribution) resolve(ctx context.Context, files packageFiles) (plugin.Contribution, error) {
	contract, err := readContract(ctx, files, w.Contract, plugincontract.ParseCapability)
	if err != nil {
		return plugin.Contribution{}, err
	}
	contribution := plugin.Contribution{ID: w.ID, Contract: contract, Background: w.Background}
	if w.ModelProviders != "" {
		body, err := files.readDeclared(ctx, w.ModelProviders)
		if err == nil {
			err = framevalue.DecodeValue(body, &contribution.ModelProviders, w.ModelProviders)
		}
		if err != nil {
			return plugin.Contribution{}, err
		}
	}
	for _, authored := range w.Requires {
		required, err := readContract(ctx, files, authored.Contract, plugincontract.ParseCapability)
		if err != nil {
			return plugin.Contribution{}, fmt.Errorf("requirement %q: %w", authored.ID, err)
		}
		contribution.Requires = append(contribution.Requires, plugin.Requirement{ID: authored.ID, Contract: required, Optional: authored.Optional})
	}
	return contribution, nil
}

func readContract[T any](ctx context.Context, files packageFiles, name string, parse func([]byte) (*T, error)) (*T, error) {
	body, err := files.readDeclared(ctx, name)
	if err != nil {
		return nil, err
	}
	contract, err := parse(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return contract, nil
}

// checkFiles reads what else the declaration names. The build proves that the
// programs of the components are there.
func checkFiles(ctx context.Context, files packageFiles, declaration plugin.Declaration) error {
	if declaration.Backend != nil {
		entry, err := files.open(ctx, declaration.Backend.Entry, maxPackageBytes)
		if err == nil {
			err = entry.Close()
		}
		if err != nil {
			return fmt.Errorf("backend: %w", err)
		}
	}
	for _, locale := range declaration.Locales {
		body, err := files.readDeclared(ctx, locale.Entry)
		if err == nil {
			_, err = decodeLocale(body, locale)
		}
		if err != nil {
			return fmt.Errorf("locale %q: %w", locale.Tag, err)
		}
	}
	return nil
}

// checkHost refuses what this Runtime does not have, or uses itself.
func checkHost(declaration plugin.Declaration, hasQuery func(string) bool) error {
	for _, contribution := range declaration.Contributions {
		if id := contribution.ID.String(); id == backend.ReceiptsExport || id == backend.ToolsExport {
			return fmt.Errorf("contribution %q: every backend has an export of this name already", id)
		}
	}
	for _, view := range declaration.TerminalViews {
		if view.List == nil {
			continue
		}
		if view.Contribution == "" && !hasQuery(view.List.Method) {
			return fmt.Errorf("terminal view %q: Runtime has no query %q", view.ID, view.List.Method)
		}
		if refresh := view.List.Refresh; refresh != "" && !slices.Contains(protocol.TopicNames(), protocol.TopicName(refresh)) {
			return fmt.Errorf("terminal view %q: Runtime has no topic %q", view.ID, refresh)
		}
	}
	return nil
}

func (c contents) release(built distribution.Release) (plugin.Release, error) {
	inventory := plugin.Inventory{Modules: c.modules, Files: make(map[string]plugin.File)}
	unit, _ := built.Manifest.Unit(backend.UnitID)
	for _, variant := range unit.Variants {
		inventory.Targets = append(inventory.Targets, plugin.Target{OS: variant.OS, Arch: variant.Arch})
	}
	for _, module := range c.modules {
		for _, path := range module.Paths {
			if file, found := built.Manifest.Artifact(path); found {
				inventory.Files[path] = plugin.File{Bytes: file.Size, Digest: file.Digest}
			}
		}
	}
	return plugin.NewRelease(built.Digest, c.declaration, inventory, c.omissions)
}
