package workspace

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
)

type SkillSource struct {
	scope      skills.Scope
	dependency plugin.Dependency
}

func RepositorySkillSource() SkillSource { return SkillSource{scope: skills.ScopeRepository} }
func UserSkillSource() SkillSource       { return SkillSource{scope: skills.ScopeUser} }

func InstallationSkillSource(release plugin.Dependency) (SkillSource, error) {
	if err := release.Validate(); err != nil {
		return SkillSource{}, fmt.Errorf("workspace: installation Skill source: %w", err)
	}
	return SkillSource{dependency: release}, nil
}

func (s SkillSource) Scope() skills.Scope { return s.scope }

func (s SkillSource) Installation() (plugin.Dependency, bool) {
	return s.dependency, s.dependency.InstallationID.Validate() == nil
}

func (s SkillSource) Validate() error {
	if _, found := s.Installation(); found {
		return nil
	}
	return s.scope.Validate()
}

type SkillSummary struct {
	RootID, Revision string
	Name             string
	Description      string
	Source           SkillSource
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
