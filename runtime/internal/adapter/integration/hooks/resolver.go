package hooks

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	apphooks "github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	"github.com/Tangerg/flame/sdk/go/repository"

	"github.com/samber/lo"
)

// Source finds the hook provider that a person chose.
type Source interface {
	HookProvider(context.Context) (Provider, bool, error)
}

type Provider interface {
	Choice() plugin.BindingChoice
	Discover(context.Context, hookprovider.Discovery) ([]hook.Hook, error)
	Evaluate(context.Context, hookprovider.Evaluation) (hookprovider.Advice, error)
}

type Resolver struct {
	home    string
	trust   apphooks.TrustStore
	source  Source
	onError func(context.Context, string, error)
}

func NewResolver(home string, trust apphooks.TrustStore, source Source, onError func(context.Context, string, error)) (*Resolver, error) {
	if lo.IsNil(source) || lo.IsNil(trust) || onError == nil || (home != "" && !filepath.IsAbs(home)) {
		return nil, errors.New("hooks: installed source, trust, diagnostics and absolute home are required")
	}
	return &Resolver{home: home, trust: trust, source: source, onError: onError}, nil
}

func (r *Resolver) For(ctx context.Context, location session.Workspace) (*apphooks.Bound, error) {
	if location.Empty() {
		return apphooks.Unbound(), nil
	}
	provider, found, err := r.source.HookProvider(ctx)
	if err != nil {
		return nil, err
	}
	if !found {
		return apphooks.Unbound(), nil
	}
	inspection, err := r.discover(ctx, location, provider, false)
	if err != nil {
		return nil, err
	}
	repositoryRule := func(rule hook.Hook) bool { return rule.Scope == hook.ScopeRepository }
	if !inspection.Trusted() {
		inspection.Hooks = slices.DeleteFunc(slices.Clone(inspection.Hooks), repositoryRule)
	}
	checkGrant := slices.ContainsFunc(inspection.Hooks, repositoryRule)
	evaluate := func(ctx context.Context, directory session.Workspace, event hookprovider.Evaluation) (hookprovider.Advice, error) {
		// A running turn may keep its original global rules, but cannot acquire
		// replacement repository commands or outlive their reviewed grant.
		if checkGrant {
			current, err := r.discover(ctx, location, provider, false)
			if err != nil {
				return hookprovider.Advice{}, err
			}
			if !current.Trusted() || current.Version() != inspection.Version() {
				event.Rules = slices.DeleteFunc(slices.Clone(event.Rules), repositoryRule)
			}
			if len(event.Rules) == 0 {
				return hookprovider.Advice{Decision: hook.CommandDecision{Verdict: hook.CommandAllow}}, nil
			}
		}
		if err := directoryid.Verify(directory); err != nil {
			return hookprovider.Advice{}, err
		}
		return provider.Evaluate(ctx, event)
	}
	return apphooks.NewBound(inspection.Hooks, evaluate, r.onError)
}

func (r *Resolver) Inspect(ctx context.Context, location session.Workspace) (apphooks.Inspection, error) {
	if location.Empty() {
		return apphooks.Inspection{}, nil
	}
	provider, found, err := r.source.HookProvider(ctx)
	if err != nil {
		return apphooks.Inspection{}, err
	}
	if !found {
		return r.repository(ctx, location)
	}
	return r.discover(ctx, location, provider, true)
}

// repository is what an inspection knows before a provider finds any rules.
func (r *Resolver) repository(ctx context.Context, location session.Workspace) (apphooks.Inspection, error) {
	var empty apphooks.Inspection
	if err := directoryid.Verify(location); err != nil {
		return empty, fmt.Errorf("%w: %w", workspaceapp.ErrCWDUnavailable, err)
	}
	root, err := repository.Root(location.Path())
	if err != nil {
		return empty, fmt.Errorf("hooks: locate repository root: %w", err)
	}
	rootID, err := directoryid.Of(root)
	if err != nil {
		return empty, err
	}
	grant, err := r.trust.Read(ctx, rootID)
	if err != nil {
		return empty, err
	}
	return apphooks.Inspection{RepositoryRoot: root, RepositoryID: rootID, WorkspaceID: location.ID(), Grant: grant}, nil
}

func (r *Resolver) discover(ctx context.Context, location session.Workspace, provider Provider, review bool) (apphooks.Inspection, error) {
	var empty apphooks.Inspection
	inspection, err := r.repository(ctx, location)
	if err != nil {
		return empty, err
	}
	root := inspection.RepositoryRoot
	// Never load an untrusted project's configuration during normal execution.
	query := hookprovider.Discovery{CWD: location.Path(), RepositoryRoot: root, Home: r.home, IncludeRepository: review || inspection.Grant.Configuration != ""}
	inspection.Hooks, err = provider.Discover(ctx, query)
	if err != nil {
		return empty, fmt.Errorf("hooks: discover installed rules: %w", err)
	}
	if err := inspection.ValidateFor(location.Path()); err != nil {
		return empty, err
	}
	var files []string
	seen := make(map[string]bool)
	for _, rule := range inspection.Hooks {
		if rule.Scope != hook.ScopeRepository {
			continue
		}
		if !query.IncludeRepository {
			return empty, errors.New("hooks: source returned untrusted repository rules")
		}
		if seen[rule.Source] {
			continue
		}
		seen[rule.Source] = true
		version, err := sourceVersion(root, rule.Source)
		if err != nil {
			return empty, err
		}
		files = append(files, version)
	}
	if err := inspection.Capture(provider.Choice(), files); err != nil {
		return empty, err
	}
	return inspection, nil
}

func sourceVersion(root, path string) (string, error) {
	found, err := filesystem.At(path).Stat()
	if err != nil {
		return "", err
	}
	source, err := filesystem.ResolveInside(root, path)
	if errors.Is(err, filesystem.ErrOutside) {
		return "", apphooks.ErrNoAuthority
	}
	if err != nil {
		return "", err
	}
	file, err := filesystem.At(source.Path()).Expect(found).Open(hook.MaxConfigurationFileBytes)
	if err != nil {
		return "", err
	}
	defer file.Close()
	id, err := file.ID()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%q:%s:%d:%d", source.Path(), id, file.Info().ModTime().UnixNano(), file.Info().Size()), nil
}
