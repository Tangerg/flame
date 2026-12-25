package plugins

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/runtime/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

type catalog interface {
	ProtectsInstallation(context.Context, identity.InstallationID) (bool, error)
	RetainsRelease(context.Context, plugin.Dependency) (bool, error)
	InUse(context.Context, plugin.Dependency) (bool, error)
	Get(context.Context, framevalue.Digest) (plugin.Release, error)
}

type packages interface {
	Materialize(context.Context, string) (Candidate, error)
	Reclaim(context.Context, ...framevalue.Digest) error
	Verify(context.Context, framevalue.Digest) error
	Realize(context.Context, plugin.Installation, plugin.Release) (Realization, error)
	ReadResource(context.Context, plugin.Installation, string) ([]byte, error)
	ReadLocale(context.Context, plugin.Installation, plugin.Locale) (map[string]string, error)
}

type Candidate interface {
	Release() plugin.Release
	Close() error
	Discard(context.Context) error
}

// connections are the external servers, whose directory an installed Connector
// can own.
type connections interface {
	WithdrawInstallation(context.Context, []mcpserver.ID) error
	ReconcileInstallation(context.Context, []mcpserver.ID) error
}

// backends are the processes of the installed plugins. Follow brings them into
// line with a committed change of the plugins or of the choices between them.
type backends interface {
	Follow(context.Context) error
}

type installationStore interface {
	Store
	SaveStaged(context.Context, identity.InstallationID, string, *plugin.StagedRelease) error
	SaveReleaseTracking(context.Context, identity.InstallationID, string, string) error
	SaveManagement(context.Context, identity.InstallationID, string, plugin.Management) error
}

type Coordinator struct {
	lifetime    context.Context
	framework   *FrameworkDefinitions
	store       installationStore
	catalog     catalog
	packages    packages
	sources     Catalogs
	connections connections
	backends    backends
	bindings    *Bindings
	publish     invalidation.Publish
	transact    func(context.Context, func(context.Context) error) error
	followWake  chan struct{}
}

func New(lifetime context.Context, framework *FrameworkDefinitions, store installationStore, catalog catalog, packages packages, sources Catalogs, connections connections, backends backends, bindings *Bindings, transact func(context.Context, func(context.Context) error) error, publish invalidation.Publish) (*Coordinator, error) {
	if framework == nil {
		return nil, errors.New("plugins: framework definitions are required")
	}
	if lo.IsNil(lifetime) {
		return nil, errors.New("plugins: runtime lifetime is required")
	}
	for _, required := range []struct {
		name  string
		value any
	}{
		{"installation store", store}, {"release catalog", catalog}, {"packages", packages},
		{"package catalogs", sources}, {"connections", connections}, {"backends", backends}, {"bindings", bindings}, {"transaction", transact}, {"invalidations", publish},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("plugins: %s is required", required.name)
		}
	}
	return &Coordinator{lifetime: lifetime, framework: framework, store: store, catalog: catalog, packages: packages, sources: sources, connections: connections, backends: backends, bindings: bindings, transact: transact, publish: publish, followWake: make(chan struct{}, 1)}, nil
}

type Inspection struct {
	Management         plugin.Management
	DistributionDigest framevalue.Digest
	Version            string
	View               plugin.View
	Selected           plugin.Release
	Staged             *plugin.Release
	FollowCatalog      string
	Realization        Realization
	Presentation       Presentation
}

func (c *Coordinator) installationSnapshot(ctx context.Context, id identity.InstallationID) (plugin.Snapshot, error) {
	snapshot, found, err := c.store.Get(ctx, id)
	if err != nil {
		return plugin.Snapshot{}, err
	}
	if !found {
		return plugin.Snapshot{}, plugin.ErrNotFound
	}
	return snapshot, nil
}

type Presentation string

const (
	PresentationAdmitted Presentation = "admitted"
	PresentationWithheld Presentation = "withheld"
)

type Realization struct {
	Release             ReleaseState
	UnavailableBackends []mcpserver.ServerName
}

type ReleaseState string

const (
	ReleaseAvailable   ReleaseState = "available"
	ReleaseUnavailable ReleaseState = "unavailable"
)

func (c *Coordinator) Release(ctx context.Context, ref plugin.Dependency) (plugin.Release, error) {
	if err := ref.Validate(); err != nil {
		return plugin.Release{}, err
	}
	retained, err := c.catalog.RetainsRelease(ctx, ref)
	if err != nil {
		return plugin.Release{}, err
	}
	if !retained {
		return plugin.Release{}, plugin.ErrNotFound
	}
	return c.catalog.Get(ctx, ref.Digest)
}

func (c *Coordinator) List(ctx context.Context) ([]Inspection, error) {
	installations, err := c.store.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("plugins: list installations: %w", err)
	}
	result := make([]Inspection, 0, len(installations))
	for _, snapshot := range installations {
		realization, err := c.packages.Realize(ctx, snapshot.Installation, snapshot.Selected)
		if err != nil {
			return nil, fmt.Errorf("plugins: observe installation %s: %w", snapshot.Installation.ID(), err)
		}
		inspection, err := c.inspect(snapshot, realization)
		if err != nil {
			return nil, err
		}
		result = append(result, inspection)
	}
	return result, nil
}

func (c *Coordinator) inspect(snapshot plugin.Snapshot, realization Realization) (Inspection, error) {
	installation, selected := snapshot.Installation, snapshot.Selected
	view, err := installation.View(selected)
	if err != nil {
		return Inspection{}, err
	}
	inspection := Inspection{Management: snapshot.Management, Realization: realization, Version: snapshot.Version, View: view, Selected: selected, Staged: snapshot.Staged, FollowCatalog: snapshot.FollowCatalog}
	if target, ok := c.sources.DistributionTarget(installation.DistributionEntry()); ok {
		inspection.DistributionDigest = target.Source.SHA256
	}
	inspection.Presentation = PresentationWithheld
	if installation.Enabled() && inspection.Realization.Release == ReleaseAvailable {
		inspection.Presentation = PresentationAdmitted
	}
	return inspection, nil
}

type InstallRequest struct {
	PackageInput
	RequireIsolation bool
}

func (c *Coordinator) Install(ctx context.Context, request InstallRequest, reply operation.Reply[Inspection]) (err error) {
	id, err := identity.ParseInstallation(uuid.NewString())
	if err != nil {
		return fmt.Errorf("plugins: allocate installation identity: %w", err)
	}
	candidate, err := c.sources.Acquire(ctx, request.PackageInput)
	if err != nil {
		return fmt.Errorf("%w: %w", plugin.ErrPackage, err)
	}
	defer finishCandidate(ctx, candidate, id, &err)
	release := candidate.Release()
	if request.RequireIsolation && !release.Isolated() {
		return fmt.Errorf("%w: source does not declare the isolated execution profile", plugin.ErrIsolation)
	}
	installation, err := plugin.New(id, request.Source, release)
	if err != nil {
		return fmt.Errorf("plugins: admit installation: %w", err)
	}
	servers, err := release.InstallationServerIDs(id)
	if err != nil {
		return err
	}
	accept, err := c.prepareReceipt(ctx, installation, release, reply)
	if err != nil {
		return err
	}
	intent := InstallationIntent{Management: plugin.Manual, settle: func(tx context.Context, change framehost.InstallationChange, _ []framevalue.Digest) error {
		if change.Before != nil || change.After == nil || change.After.ID != id.Host() || change.After.Release != installation.Selected() {
			return plugin.ErrStale
		}
		return accept(tx)
	}}
	commitErr := c.framework.install(ctx, installation, release, intent)
	if framehost.InstallationConclusion(commitErr) != framehost.Committed {
		return FrameworkError(commitErr)
	}
	changes := presenceChanges(release)
	changes.servers = servers
	changes.publish(c.publish)
	if commitErr != nil {
		slog.WarnContext(ctx, "committed plugin installation could not fully reconcile", telemetry.InstallationID(id), telemetry.Error(commitErr))
	}
	return nil
}

func (d *FrameworkDefinitions) currentFrameworkInstallation(snapshot plugin.Snapshot) (framehost.InstallationRecord, error) {
	expected, found := d.host.Installation(snapshot.Installation.ID().Host())
	if !found {
		return framehost.InstallationRecord{}, plugin.ErrNotFound
	}
	configuration, err := EncodeFrameworkConfiguration(snapshot.Installation.Snapshot())
	if err != nil {
		return framehost.InstallationRecord{}, err
	}
	if expected.Release != snapshot.Selected.Digest() || expected.Enabled != snapshot.Installation.Enabled() || !bytes.Equal(expected.Configuration, configuration) {
		return framehost.InstallationRecord{}, plugin.ErrStale
	}
	return expected, nil
}

func changedServerIDs(installation plugin.Installation, before plugin.Snapshot, after plugin.Release) ([]mcpserver.ID, error) {
	changed, err := installation.ChangedServers(before.Installation, before.Selected, after)
	if err != nil {
		return nil, err
	}
	ids := make([]mcpserver.ID, 0, len(changed))
	for _, name := range changed {
		server, err := installation.ServerID(name)
		if err != nil {
			return nil, err
		}
		ids = append(ids, server)
	}
	return ids, nil
}

func (d *FrameworkDefinitions) update(ctx context.Context, before plugin.Snapshot, installation plugin.Installation, after plugin.Release, intent InstallationIntent) error {
	expected, err := d.currentFrameworkInstallation(before)
	if err != nil {
		return err
	}
	config, err := d.installationConfig(installation, after)
	if err != nil {
		return FrameworkError(err)
	}
	intent.ExpectedVersion = before.Version
	intent.release = after
	config.Intent = intent
	// The acknowledgement belongs to the committed installation. Each new backend acquisition
	// joins prior instances before opening a session, so existing Uses can drain independently.
	_, err = d.host.Update(ctx, expected, config)
	return FrameworkError(err)
}

// realizeInstallationChange brings what runs into line with a committed change
// before clients read again.
func (c *Coordinator) realizeInstallationChange(ctx context.Context, id identity.InstallationID, changes catalogChanges, commitErr error, released ...framevalue.Digest) {
	ctx, finish := c.realizationContext(ctx)
	defer finish()
	withdrawErr := c.connections.WithdrawInstallation(ctx, changes.servers)
	followErr := c.backends.Follow(ctx)
	changes.publish(c.publish)
	reconcileErr := c.connections.ReconcileInstallation(ctx, changes.servers)
	if err := errors.Join(commitErr, withdrawErr, followErr, reconcileErr, c.packages.Reclaim(ctx, released...)); err != nil {
		slog.WarnContext(ctx, "committed plugin change could not fully reconcile", telemetry.InstallationID(id), telemetry.Error(err))
	}
}

// A committed change must survive request cancellation; shutdown retires its I/O
// through the Runtime's cancellation root.
func (c *Coordinator) realizationContext(request context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(context.WithoutCancel(request))
	stop := context.AfterFunc(c.lifetime, func() { cancel(context.Cause(c.lifetime)) })
	if cause := context.Cause(c.lifetime); cause != nil {
		cancel(cause)
	}
	return ctx, func() {
		stop()
		cancel(nil)
	}
}

type InstallationTarget struct {
	ID      identity.InstallationID
	Version string
}

func (c *Coordinator) target(ctx context.Context, target InstallationTarget, expected framevalue.Digest) (plugin.Snapshot, error) {
	current, err := c.installationSnapshot(ctx, target.ID)
	if err != nil {
		return plugin.Snapshot{}, err
	}
	if current.Version != target.Version {
		return plugin.Snapshot{}, plugin.ErrVersionConflict
	}
	if !expected.IsZero() && current.Selected.Digest() != expected {
		return plugin.Snapshot{}, plugin.ErrStale
	}
	return current, nil
}

// Frame owns admission while it commits the installation. Acquiring a
// distribution lease inside that transaction would re-enter admission.
// Bind the observation to the exact configuration and read the new version
// and staged slot from the same transaction that writes the receipt.
func (c *Coordinator) prepareReceipt(ctx context.Context, installation plugin.Installation, release plugin.Release, reply operation.Reply[Inspection]) (func(context.Context) error, error) {
	realization, err := c.packages.Realize(ctx, installation, release)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		return reply(ctx, func(tx context.Context) (Inspection, error) {
			current, err := c.installationSnapshot(tx, installation.ID())
			if err != nil {
				return Inspection{}, err
			}
			if current.Selected.Digest() != release.Digest() || current.Installation.Enabled() != installation.Enabled() || !current.Installation.SameConfiguration(installation) {
				return Inspection{}, plugin.ErrStale
			}
			return c.inspect(current, realization)
		})
	}, nil
}

func (c *Coordinator) unchanged(ctx context.Context, before plugin.Snapshot, reply operation.Reply[Inspection]) error {
	accept, err := c.prepareReceipt(ctx, before.Installation, before.Selected, reply)
	if err != nil {
		return err
	}
	return c.transact(ctx, func(tx context.Context) error {
		if _, err := c.target(tx, InstallationTarget{ID: before.Installation.ID(), Version: before.Version}, before.Selected.Digest()); err != nil {
			return err
		}
		return accept(tx)
	})
}
