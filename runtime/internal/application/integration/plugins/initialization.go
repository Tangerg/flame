package plugins

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/google/uuid"
)

type distributionStore interface {
	Store
	// ReceivedPackages names the packages that this home got from a distribution,
	// also those that a person has removed since.
	ReceivedPackages(context.Context) ([]string, error)
	MarkReceived(context.Context, []string) error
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

func (d Distribution) Activate(ctx context.Context, framework *FrameworkDefinitions, store distributionStore, packages packages, selections SelectionStore, compositions CompositionStore) error {
	if framework == nil || len(d.Packages) > plugin.MaxInstallations {
		return plugin.ErrInvalid
	}
	if err := d.receive(ctx, framework, store, packages, selections); err != nil {
		return err
	}
	return d.reconcile(ctx, framework, store, packages, selections, compositions)
}

// receive installs what the preset lists and this home never got: everything in
// a new home, and later what an update adds. A package comes once, so one that a
// person removed stays away. An interrupted start is finished by the next one.
func (d Distribution) receive(ctx context.Context, framework *FrameworkDefinitions, store distributionStore, packages packages, selections SelectionStore) error {
	received, err := store.ReceivedPackages(ctx)
	if err != nil {
		return err
	}
	if d.Packages == nil && len(received) == 0 {
		return errors.New("plugins: a new home requires a distribution with preset.json")
	}
	var added []DistributionPackage
	var names []string
	for _, item := range d.Packages {
		if !slices.Contains(received, item.Entry.Name) {
			added = append(added, item)
			names = append(names, item.Entry.Name)
		}
	}
	if len(added) == 0 {
		return nil
	}
	defaults, err := d.install(ctx, framework, store, packages, added)
	if err != nil {
		return err
	}
	if err := selectDefaults(ctx, selections, defaults); err != nil {
		return err
	}
	return store.MarkReceived(ctx, names)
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

// install publishes nothing unless every package is intact, and returns the
// roles that the packages take by default.
func (d Distribution) install(ctx context.Context, framework *FrameworkDefinitions, store Store, packages packages, added []DistributionPackage) (_ []plugin.SelectionRecord, err error) {
	candidates := make([]distributionCandidate, 0, len(added))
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
	releases := make(map[string]plugin.Release, len(added))
	for _, source := range added {
		candidate, err := source.Acquire(ctx, packages)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, distributionCandidate{DistributionPackage: source, candidate: candidate})
		releases[source.Entry.Name] = candidate.Release()
	}
	defaults, err := d.defaults(releases)
	if err != nil {
		return nil, err
	}
	for _, source := range candidates {
		if err := source.install(ctx, framework, store); err != nil {
			return nil, fmt.Errorf("plugins: install distribution source %q: %w", source.Directory, err)
		}
	}
	return defaults, nil
}

type distributionCandidate struct {
	DistributionPackage
	candidate Candidate
}

func (entry distributionCandidate) install(ctx context.Context, framework *FrameworkDefinitions, store Store) error {
	release := entry.candidate.Release()
	id, err := firstPartyID(release.Name())
	if err != nil {
		return err
	}
	if _, found, err := store.Get(ctx, id); err != nil || found {
		return err
	}
	installation, err := plugin.New(id, entry.Entry.Source, release)
	if err != nil {
		return err
	}
	if entry.Enabled {
		installation, err = installation.Enable(release)
		if err != nil {
			return err
		}
	}
	return framework.install(ctx, installation, release, InstallationIntent{Management: plugin.Distribution})
}

func firstPartyID(name string) (identity.InstallationID, error) {
	return identity.ParseInstallation(uuid.NewSHA1(uuid.NameSpaceURL, []byte("io.github.tangerg.flame/first-party/"+name)).String())
}

// defaults are the roles that the preset gives to the added releases.
func (d Distribution) defaults(added map[string]plugin.Release) ([]plugin.SelectionRecord, error) {
	var records []plugin.SelectionRecord
	seen := make(map[string]bool, len(d.Providers))
	for _, initial := range d.Providers {
		entry, found := d.Find(initial.Package)
		if !found {
			return nil, fmt.Errorf("plugins: distribution provider package %q is absent", initial.Package)
		}
		if !entry.Enabled {
			return nil, fmt.Errorf("plugins: distribution provider package %q must be enabled", initial.Package)
		}
		release, found := added[initial.Package]
		if !found {
			continue
		}
		contribution, err := plugin.ParseContributionID(initial.Contribution)
		if err != nil {
			return nil, err
		}
		declared, found := release.Contribution(contribution)
		if !found {
			return nil, fmt.Errorf("plugins: distribution package %q does not declare contribution %q", initial.Package, contribution)
		}
		if declared.Contract.Config().Composition != plugincontract.Selection {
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
			records = append(records, plugin.SelectionRecord{Role: role, Choice: plugin.SourceOf(id, release, declared).Choice()})
		}
	}
	return records, nil
}

// selectDefaults leaves a role alone that was decided before, also when nobody
// was chosen for it.
func selectDefaults(ctx context.Context, selections SelectionStore, defaults []plugin.SelectionRecord) error {
	decided, err := selections.List(ctx)
	if err != nil {
		return err
	}
	for _, record := range defaults {
		if slices.ContainsFunc(decided, func(current plugin.ProviderSelection) bool { return current.Snapshot().Role == record.Role }) {
			continue
		}
		record.Revision = rand.Text()
		selection, err := plugin.NewProviderSelection(record)
		if err != nil {
			return err
		}
		if err := selections.Save(ctx, selection); err != nil {
			return err
		}
	}
	return nil
}

func DistributionSource(name string, digest framevalue.Digest) plugin.PackageSource {
	return plugin.PackageSource{CatalogID: releasecatalog.Distribution, EntryID: name, SHA256: digest}
}
