package hooks

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	apphooks "github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"

	"github.com/samber/lo"
)

type Source interface {
	AcquireHooks(context.Context) (Use, error)
}

type Use interface {
	Provider() plugin.BindingChoice
	Discover(context.Context, hookprovider.Discovery) ([]hook.Hook, error)
	Evaluate(context.Context, hookprovider.Evaluation) (hookprovider.Advice, error)
	Close() error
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

func (r *Resolver) For(ctx context.Context, cwd string) (*apphooks.Bound, error) {
	if cwd == "" {
		return apphooks.Unbound(), nil
	}
	use, err := r.source.AcquireHooks(ctx)
	if err != nil {
		return nil, err
	}
	if lo.IsNil(use) {
		return apphooks.Unbound(), nil
	}
	inspection, err := r.inspect(ctx, cwd, use, false)
	if err != nil {
		return nil, errors.Join(err, use.Close())
	}
	evaluate := use.Evaluate
	repositoryRule := func(rule hook.Hook) bool { return rule.Scope == hook.ScopeRepository }
	if !inspection.Trusted() {
		inspection.Hooks = slices.DeleteFunc(slices.Clone(inspection.Hooks), repositoryRule)
	} else if slices.ContainsFunc(inspection.Hooks, repositoryRule) {
		// A running turn may keep its original global rules, but cannot acquire
		// replacement repository commands or outlive their reviewed grant.
		evaluate = func(ctx context.Context, event hookprovider.Evaluation) (hookprovider.Advice, error) {
			current, err := r.inspect(ctx, cwd, use, false)
			if err != nil {
				return hookprovider.Advice{}, err
			}
			if !current.Trusted() || current.Version() != inspection.Version() {
				event.Rules = slices.DeleteFunc(slices.Clone(event.Rules), repositoryRule)
			}
			if len(event.Rules) == 0 {
				return hookprovider.Advice{Decision: hook.CommandDecision{Verdict: hook.CommandAllow}}, nil
			}
			return use.Evaluate(ctx, event)
		}
	}
	bound, err := apphooks.NewBound(inspection.Hooks, evaluate, r.onError, use.Close)
	if err != nil {
		return nil, errors.Join(err, use.Close())
	}
	return bound, nil
}

func (r *Resolver) Inspect(ctx context.Context, cwd string) (_ apphooks.Inspection, returned error) {
	if cwd == "" {
		return apphooks.Inspection{}, nil
	}
	use, err := r.source.AcquireHooks(ctx)
	if err != nil {
		return apphooks.Inspection{}, err
	}
	if !lo.IsNil(use) {
		defer func() { returned = errors.Join(returned, use.Close()) }()
	}
	return r.inspect(ctx, cwd, use, true)
}

func (r *Resolver) inspect(ctx context.Context, cwd string, use Use, review bool) (apphooks.Inspection, error) {
	var empty apphooks.Inspection
	root, err := repository.Root(cwd)
	if err != nil {
		return empty, fmt.Errorf("hooks: locate repository root: %w", err)
	}
	rootID, err := repository.DirectoryID(root)
	if err != nil {
		return empty, err
	}
	id, err := repository.DirectoryID(cwd)
	if err != nil {
		return empty, err
	}
	grant, err := r.trust.Read(ctx, rootID)
	if err != nil {
		return empty, err
	}
	inspection := apphooks.Inspection{RepositoryRoot: root, RepositoryID: rootID, WorkspaceID: id, Grant: grant}
	if lo.IsNil(use) {
		return inspection, nil
	}
	// Never load an untrusted project's configuration during normal execution.
	query := hookprovider.Discovery{CWD: cwd, RepositoryRoot: root, Home: r.home, IncludeRepository: review || grant.Configuration != ""}
	inspection.Hooks, err = use.Discover(ctx, query)
	if err != nil {
		return empty, fmt.Errorf("hooks: discover installed rules: %w", err)
	}
	if err := inspection.ValidateFor(cwd); err != nil {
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
	if err := inspection.Capture(use.Provider(), files); err != nil {
		return empty, err
	}
	return inspection, nil
}

func sourceVersion(root, path string) (string, error) {
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, canonical)
	if err != nil || !filepath.IsLocal(relative) {
		return "", apphooks.ErrNoAuthority
	}
	handle, opened, err := filesystem.OpenFile(canonical, hook.MaxConfigurationFileBytes)
	if err != nil {
		return "", err
	}
	defer handle.Close()
	id, err := filesystem.FileID(handle)
	if err != nil {
		return "", err
	}
	if err := filesystem.VerifyPathVersion(handle, opened, path); err != nil {
		return "", err
	}
	return fmt.Sprintf("%q:%s:%d:%d", canonical, id, opened.ModTime().UnixNano(), opened.Size()), nil
}
