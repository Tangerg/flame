package hooks

import (
	"crypto/sha256"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	hookdata "github.com/Tangerg/flame/sdk/go/hook"
)

var errInvalidInspection = errors.New("hooks: invalid inspection")

func (i Inspection) ValidateFor(workspaceRoot string) error {
	if !canonicalAbsolutePath(workspaceRoot) {
		return fmt.Errorf("%w: workspace root %q is not a canonical absolute path", errInvalidInspection, workspaceRoot)
	}
	if err := hookdata.ValidateHookCascade(len(i.Hooks)); err != nil {
		return fmt.Errorf("%w: %w", errInvalidInspection, err)
	}
	if i.RepositoryRoot != "" {
		if !canonicalAbsolutePath(i.RepositoryRoot) {
			return fmt.Errorf("%w: repository root %q is not a canonical absolute path", errInvalidInspection, i.RepositoryRoot)
		}
		if !pathContains(i.RepositoryRoot, workspaceRoot) {
			return fmt.Errorf("%w: repository root %q does not contain workspace %q", errInvalidInspection, i.RepositoryRoot, workspaceRoot)
		}
	} else if i.Trusted() {
		return fmt.Errorf("%w: trusted repository has no root", errInvalidInspection)
	}

	for index, hook := range i.Hooks {
		if err := hook.Validate(); err != nil {
			return fmt.Errorf("%w: hook %d: %w", errInvalidInspection, index+1, err)
		}
		if !canonicalAbsolutePath(hook.Source) {
			return fmt.Errorf("%w: hook %d source %q is not a canonical absolute path", errInvalidInspection, index+1, hook.Source)
		}
		switch hook.Scope {
		case hookdata.ScopeGlobal:
		case hookdata.ScopeRepository:
			if i.RepositoryRoot == "" {
				return fmt.Errorf("%w: repository hook %d has no repository root", errInvalidInspection, index+1)
			}
			if !pathContains(i.RepositoryRoot, hook.Source) {
				return fmt.Errorf("%w: repository hook %d source %q is outside repository root %q", errInvalidInspection, index+1, hook.Source, i.RepositoryRoot)
			}
		default:
			return fmt.Errorf("%w: hook %d has unknown scope %q", errInvalidInspection, index+1, hook.Scope)
		}
	}
	return nil
}

func canonicalAbsolutePath(value string) bool {
	return filepath.IsAbs(value) && value == filepath.Clean(value)
}

func pathContains(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	if err != nil || filepath.IsAbs(relative) {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

type Grant struct {
	Revision      string
	Configuration string
}

type Inspection struct {
	RepositoryRoot string
	RepositoryID   string
	WorkspaceID    string
	Hooks          []hookdata.Hook
	Grant          Grant
	configuration  string
}

func (i *Inspection) Capture(provider plugin.BindingChoice, files []string) error {
	var rules []hookdata.Hook
	for _, rule := range i.Hooks {
		if rule.Scope == hookdata.ScopeRepository {
			rules = append(rules, rule)
		}
	}
	raw, err := json.Marshal(struct {
		WorkspaceID, RepositoryID string
		Provider                  plugin.BindingChoice
		Files                     []string
		Rules                     []hookdata.Hook
	}{i.WorkspaceID, i.RepositoryID, provider, files, rules})
	if err != nil {
		return err
	}
	i.configuration = fmt.Sprintf("%x", sha256.Sum256(raw))
	return nil
}

func (i Inspection) Trusted() bool {
	return i.configuration != "" && i.Grant.Configuration == i.configuration
}

func (i Inspection) Version() string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q", []string{i.WorkspaceID, i.RepositoryID, i.configuration, i.Grant.Revision})))
}
