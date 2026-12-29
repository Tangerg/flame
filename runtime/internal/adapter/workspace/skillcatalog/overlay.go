package skillcatalog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	domainskills "github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/skill"

	skillspec "github.com/Tangerg/scope/skills"
)

// Select answers no source when nothing is selected. A restored Run passes the
// selection it kept.
func Select(ctx context.Context, workspaceRoot session.Workspace, userDir string, sources Sources, recordUse func(context.Context, string), kept *Selection) (skillspec.ResourceSource, Selection, error) {
	if recordUse == nil {
		return nil, nil, errors.New("skillcatalog: a user Skill recorder is required")
	}
	selected, err := resolveSkills(ctx, workspaceRoot, userDir, sources, kept)
	if err != nil || len(selected.choices) == 0 {
		return nil, nil, err
	}
	return &runtimeSkillOverlay{selected: selected, recordUse: recordUse}, selected.choices, nil
}

type runtimeSkillOverlay struct {
	selected  *resolvedSkills
	recordUse func(context.Context, string)
}

func (s *runtimeSkillOverlay) List(ctx context.Context) ([]skillspec.Summary, error) {
	catalog, err := s.selected.list(ctx)
	if err != nil {
		return nil, err
	}
	summaries := make([]skillspec.Summary, 0, len(catalog.Skills))
	for _, entry := range catalog.Skills {
		summaries = append(summaries, skillspec.Summary{Name: entry.Name, Description: entry.Description})
	}
	return summaries, nil
}

func (s *runtimeSkillOverlay) Lookup(ctx context.Context, name string) (skillspec.Summary, error) {
	reader, err := s.selected.find(ctx, name)
	if err != nil {
		return skillspec.Summary{}, err
	}
	return reader.Lookup(ctx, name)
}

func (s *runtimeSkillOverlay) Load(ctx context.Context, name string) (*skillspec.Skill, error) {
	reader, err := s.selected.find(ctx, name)
	if err != nil {
		return nil, err
	}
	document, _, err := reader.document(ctx, name)
	if err == nil && s.selected.choices[name].Scope() == skill.User {
		s.recordUse(ctx, name)
	}
	return document, err
}

func (s *runtimeSkillOverlay) OpenResource(ctx context.Context, name, resource string) (fs.File, error) {
	reader, err := s.selected.find(ctx, name)
	if err != nil {
		return nil, err
	}
	return reader.OpenResource(ctx, name, resource)
}

func (s *resolvedSkills) get(ctx context.Context, name string) (workspaceapp.SkillDetail, error) {
	reader, err := s.find(ctx, name)
	if err != nil {
		return workspaceapp.SkillDetail{}, err
	}
	skill, content, err := reader.document(ctx, name)
	if err != nil {
		return workspaceapp.SkillDetail{}, err
	}
	path := reader.documentPath(name)
	return workspaceapp.SkillDetail{
		SkillSummary: workspaceapp.SkillSummary{Name: skill.Name, Description: skill.Description, Source: s.choices[name], Revision: skilldocument.Revision(content)},
		Path:         path, Instructions: skill.Instructions,
	}, nil
}

func (s *resolvedSkills) list(ctx context.Context) (workspaceapp.SkillDiscovery, error) {
	if err := skillSourceContextError(ctx, skillSourceList); err != nil {
		return workspaceapp.SkillDiscovery{}, err
	}
	out := workspaceapp.SkillDiscovery{Skills: []workspaceapp.SkillSummary{}, Diagnostics: []workspaceapp.SkillDiagnostic{}}
	counts := make(map[workspaceapp.SkillSource]int)
	for _, name := range s.names() {
		detail, err := s.get(ctx, name)
		if cancelErr := skillSourceContextError(ctx, skillSourceList); cancelErr != nil {
			return workspaceapp.SkillDiscovery{}, errors.Join(err, cancelErr)
		}
		switch {
		case errors.Is(err, errPackageSkillConflict):
			out.Diagnostics = append(out.Diagnostics, workspaceapp.SkillDiagnostic{Name: name, Detail: "Multiple installations supply this Skill; disable a package copy or provide an explicit repository/user override."})
			continue
		case errors.Is(err, skillspec.ErrInvalidSkill):
			out.Diagnostics = append(out.Diagnostics, workspaceapp.SkillDiagnostic{Name: name, Detail: "Invalid SKILL.md; provide a regular document with valid frontmatter and the selected bundle's name."})
			continue
		case errors.Is(err, domainskills.ErrDocumentTooLarge):
			out.Diagnostics = append(out.Diagnostics, workspaceapp.SkillDiagnostic{Name: name, Detail: "SKILL.md exceeds the 1 MiB document limit; move supporting material into resource files."})
			continue
		case errors.Is(err, workspaceapp.ErrSkillUnavailable):
			out.Diagnostics = append(out.Diagnostics, workspaceapp.SkillDiagnostic{Name: name, Detail: "Installed Skill unavailable; verify its selected release and current installation approval."})
			continue
		case errors.Is(err, skillspec.ErrSkillNotFound):
			continue
		case err != nil:
			return workspaceapp.SkillDiscovery{}, err
		}
		if _, installed := detail.Source.Installation(); !installed && s.installedCopies[name] > 0 {
			out.Diagnostics = append(out.Diagnostics, workspaceapp.SkillDiagnostic{Name: name, Detail: "An explicit repository/user Skill overrides the installed package copy."})
		}
		counts[detail.Source]++
		if counts[detail.Source] > domainskills.MaxSkillsPerSource {
			return workspaceapp.SkillDiscovery{}, fmt.Errorf("%w: selected source exceeds %d Skills", domainskills.ErrLibraryCapacity, domainskills.MaxSkillsPerSource)
		}
		out.Skills = append(out.Skills, detail.SkillSummary)
	}
	return out, nil
}

func openRuntimeSkillSource(root, boundary string) (*directory, error) {
	present, err := skillSourceDirectory(root)
	if err != nil || !present {
		return nil, err
	}
	physical, err := filesystem.ResolveInside(boundary, root)
	if errors.Is(err, filesystem.ErrOutside) {
		return nil, fmt.Errorf("skillcatalog: root %q resolves outside %q: %w", root, boundary, workspaceapp.ErrPathOutsideRoot)
	}
	if err != nil {
		return nil, fmt.Errorf("skillcatalog: resolve root %q: %w", root, err)
	}
	id, err := directoryid.Of(physical.Path())
	if err != nil {
		return nil, err
	}
	bound, err := session.NewWorkspace(id, physical.Path())
	if err != nil {
		return nil, err
	}
	return &directory{root: bound}, nil
}

// Existing aliases and non-directories must not silently become absence and expose
// a lower-precedence catalog.
func skillSourceDirectory(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("skillcatalog: inspect Skill source %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		info, err = os.Stat(path)
		if err != nil {
			return false, fmt.Errorf("skillcatalog: resolve Skill source %q: %w", path, err)
		}
	}
	if !info.IsDir() {
		return false, fmt.Errorf("skillcatalog: Skill source %q is not a directory", path)
	}
	return true, nil
}
