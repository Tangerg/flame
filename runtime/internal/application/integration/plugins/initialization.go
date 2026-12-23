package plugins

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/google/uuid"
)

type initializationStore interface {
	Store
	Initialized(context.Context) (bool, error)
	MarkInitialized(context.Context) error
}

type DefaultProvider struct {
	Package      string `json:"package"`
	Contribution string `json:"contribution"`
}

type DistributionPackage struct {
	Directory string
	Entry     CatalogEntry
	Enabled   bool
}

type Distribution struct {
	Packages  []DistributionPackage
	Providers []DefaultProvider
}

func (d Distribution) Find(name string) (DistributionPackage, bool) {
	for _, item := range d.Packages {
		if item.Entry.Name == name {
			return item, true
		}
	}
	return DistributionPackage{}, false
}

func (d Distribution) Activate(ctx context.Context, framework *FrameworkDefinitions, store initializationStore, packages packages, selections SelectionStore, compositions CompositionStore) error {
	if framework == nil || len(d.Packages) > plugin.MaxInstallations {
		return plugin.ErrInvalid
	}
	initialized, err := store.Initialized(ctx)
	if err != nil {
		return err
	}
	if initialized {
		return d.reconcile(ctx, framework, store, packages, selections, compositions)
	}
	if d.Packages == nil {
		return errors.New("plugins: initial distribution requires preset.json")
	}
	defaults, err := installDistribution(ctx, framework, store, packages, d)
	if err != nil {
		return err
	}
	if err := selectInitialProviders(ctx, store, selections, defaults); err != nil {
		return err
	}
	return store.MarkInitialized(ctx)
}

func (item DistributionPackage) Acquire(ctx context.Context, packages packages) (Candidate, error) {
	candidate, err := packages.Materialize(ctx, item.Directory)
	if err != nil {
		return nil, fmt.Errorf("plugins: preflight distribution source %q: %w", item.Directory, err)
	}
	if candidate.Release().Digest() != item.Entry.Source.SHA256 || candidate.Release().Name() != item.Entry.Name {
		return nil, errors.Join(plugin.ErrUntrusted, candidate.Discard(ctx))
	}
	return candidate, nil
}

func installDistribution(ctx context.Context, framework *FrameworkDefinitions, store Store, packages packages, distribution Distribution) (_ []plugin.SelectionRecord, err error) {
	candidates := make([]distributionCandidate, 0, len(distribution.Packages))
	defer func() {
		failed := err != nil
		for _, source := range candidates {
			if failed {
				err = errors.Join(err, source.candidate.Discard(ctx))
			} else {
				err = errors.Join(err, source.candidate.Close())
			}
		}
	}()
	byName := make(map[string]distributionCandidate, len(distribution.Packages))
	for _, source := range distribution.Packages {
		candidate, err := source.Acquire(ctx, packages)
		if err != nil {
			return nil, err
		}
		entry := distributionCandidate{DistributionPackage: source, candidate: candidate}
		candidates = append(candidates, entry)
		name := source.Entry.Name
		byName[name] = entry
	}
	defaults, err := distributionSelections(distribution.Providers, byName)
	if err != nil {
		return nil, err
	}
	for _, source := range candidates {
		if err := source.install(ctx, framework, store, packages); err != nil {
			return nil, fmt.Errorf("plugins: initialize distribution source %q: %w", source.Directory, err)
		}
	}
	return defaults, nil
}

type distributionCandidate struct {
	DistributionPackage
	candidate Candidate
}

func (entry distributionCandidate) install(ctx context.Context, framework *FrameworkDefinitions, store Store, packages packages) error {
	release := entry.candidate.Release()
	source := entry.Entry.Source
	id, err := firstPartyID(release.Declaration().Name)
	if err != nil {
		return err
	}
	if existing, found, err := store.Get(ctx, id); err != nil {
		return err
	} else if found {
		if existing.Selected.Digest() != release.Digest() || existing.Installation.Snapshot().Source != source {
			return fmt.Errorf("%w: unfinished distribution differs from its original source", plugin.ErrStale)
		}
		return packages.Prepare(ctx, existing.Installation, existing.Selected)
	}
	installation, err := plugin.New(id, source, release)
	if err != nil {
		return err
	}
	if entry.Enabled && len(release.Declaration().Diagnostics) == 0 {
		installation, err = installation.Enable(release)
		if err != nil {
			return err
		}
	}
	if err := framework.install(ctx, installation, release, InstallationIntent{Management: plugin.Distribution}); err != nil {
		return err
	}
	return packages.Prepare(ctx, installation, release)
}

func firstPartyID(name string) (identity.InstallationID, error) {
	return identity.ParseInstallation(uuid.NewSHA1(uuid.NameSpaceURL, []byte("io.github.tangerg.flame/first-party/"+name)).String())
}

func distributionSelections(defaults []DefaultProvider, byName map[string]distributionCandidate) ([]plugin.SelectionRecord, error) {
	var records []plugin.SelectionRecord
	seen := make(map[string]bool, len(defaults))
	for _, initial := range defaults {
		entry, found := byName[initial.Package]
		if !found {
			return nil, fmt.Errorf("plugins: distribution provider package %q is absent", initial.Package)
		}
		if !entry.Enabled {
			return nil, fmt.Errorf("plugins: distribution provider package %q must be enabled", initial.Package)
		}
		contribution, err := plugin.ParseContributionID(initial.Contribution)
		if err != nil {
			return nil, err
		}
		declared, found := entry.candidate.Release().Contribution(contribution)
		if !found {
			return nil, fmt.Errorf("plugins: distribution package %q does not declare contribution %q", initial.Package, contribution)
		}
		contract, err := plugincontract.ParseCapability(declared.Contract.Bytes())
		if err != nil {
			return nil, err
		}
		if contract.Config().Composition != plugincontract.Selection {
			return nil, fmt.Errorf("plugins: distribution contribution %q is not selectable", contribution)
		}
		id, err := firstPartyID(initial.Package)
		if err != nil {
			return nil, err
		}
		for _, role := range declared.SelectionRoles() {
			if seen[role] {
				return nil, fmt.Errorf("plugins: distribution declares multiple defaults for role %q", role)
			}
			seen[role] = true
			records = append(records, plugin.SelectionRecord{Role: role, Choice: plugin.SourceOf(id, entry.candidate.Release(), declared, contract).Choice()})
		}
	}
	return records, nil
}

func selectInitialProviders(ctx context.Context, store Store, selections SelectionStore, defaults []plugin.SelectionRecord) error {
	existing, err := selections.List(ctx)
	if err != nil {
		return err
	}
	for _, record := range defaults {
		chosen, found, err := store.Get(ctx, record.Choice.Installation)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("plugins: default provider installation %q is absent", record.Choice.Installation)
		}
		if chosen.Installation.Enabled() {
			if err := initializeSelection(ctx, selections, existing, record); err != nil {
				return err
			}
		}
	}
	return nil
}

func initializeSelection(ctx context.Context, selections SelectionStore, existing []plugin.ProviderSelection, record plugin.SelectionRecord) error {
	for _, current := range existing {
		if current.Snapshot().Role != record.Role {
			continue
		}
		if current.Snapshot().Choice != record.Choice {
			return errors.New("plugins: unfinished distribution provider differs from its original choice")
		}
		return nil
	}
	record.Revision = rand.Text()
	selection, err := plugin.NewProviderSelection(record)
	if err != nil {
		return err
	}
	return selections.Save(ctx, selection)
}

func DistributionSource(name string, digest framevalue.Digest) plugin.PackageSource {
	return plugin.PackageSource{CatalogID: releasecatalog.Distribution, EntryID: name, SHA256: digest}
}
