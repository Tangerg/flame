package workspace

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/skill"
)

type SkillSource struct {
	scope   skill.Scope
	rootID  string
	release plugin.Dependency
}

func DirectorySkillSource(scope skill.Scope, rootID string) (SkillSource, error) {
	if (scope != skill.User && scope != skill.Repository) || rootID == "" {
		return SkillSource{}, fmt.Errorf("workspace: invalid skill library %q", scope)
	}
	return SkillSource{scope: scope, rootID: rootID}, nil
}

func InstallationSkillSource(release plugin.Dependency) SkillSource {
	return SkillSource{scope: skill.Installation, release: release}
}

func (s SkillSource) Scope() skill.Scope { return s.scope }
func (s SkillSource) RootID() string     { return s.rootID }
func (s SkillSource) Installation() (plugin.Dependency, bool) {
	return s.release, s.scope == skill.Installation
}

func (s SkillSource) Empty() bool { return s == SkillSource{} }

// Reference is the opaque choice a provider returns and a waiting Run keeps.
func (s SkillSource) Reference() string {
	switch s.scope {
	case skill.Installation:
		return s.release.String()
	case skill.User, skill.Repository:
		return string(s.scope) + "/" + s.rootID
	default:
		return ""
	}
}

func (s SkillSource) MarshalText() ([]byte, error) { return []byte(s.Reference()), nil }

func (s *SkillSource) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*s = SkillSource{}
		return nil
	}
	reference := string(text)
	tag, id, _ := strings.Cut(reference, "/")
	scope := skill.Scope(tag)
	if scope == skill.User || scope == skill.Repository {
		source, err := DirectorySkillSource(scope, id)
		if err != nil {
			return err
		}
		*s = source
		return nil
	}
	release, err := plugin.ParseDependency(reference)
	if err != nil {
		return err
	}
	*s = InstallationSkillSource(release)
	return nil
}

func (s SkillSource) ID(name string) string {
	return identity.DigestStrings("discovered-skill", s.Reference(), name).String()
}

type SkillSummary struct {
	Revision    string
	Name        string
	Description string
	Source      SkillSource
}

type SkillDiscovery struct {
	Skills      []SkillSummary
	Diagnostics []SkillDiagnostic
}

type SkillDiagnostic struct {
	Name   string
	Detail string
}

type SkillDetail struct {
	SkillSummary
	Path         string
	Instructions string
}
