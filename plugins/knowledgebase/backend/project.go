package main

import (
	"context"
	"log/slog"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

func (s *store) projectWork(ctx context.Context, project string) ([]workRecord, error) {
	var works []workRecord
	err := s.db.Read(ctx, func(reader framesqlite.Reader) error {
		rows, err := reader.QueryContext(ctx, workSelection+`
			AND w.revision=(SELECT MAX(h.revision) FROM research_work h WHERE h.project=w.project AND h.id=w.id)
			ORDER BY w.rowid DESC`, project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			w, err := scanWork(rows.Scan)
			if err != nil {
				return err
			}
			works = append(works, w)
		}
		return rows.Err()
	})
	return works, err
}

// A missing result means the provider failed. An unavailable result is a
// successful check of a reference whose document is no longer accessible.
func (a artifactSources) projectEvidence(ctx context.Context, project string, works []workRecord) (map[wire.ArtifactRef]researchartifact.Evidence, error) {
	byInstallation := map[string][]researchartifact.Revision{}
	seen := map[wire.ArtifactRef]bool{}
	for _, w := range works {
		ref := w.saved.Artifact
		if seen[ref] {
			continue
		}
		seen[ref] = true
		byInstallation[ref.InstallationID] = append(byInstallation[ref.InstallationID], researchartifact.Revision{ID: ref.ID, Revision: ref.Revision})
	}
	results := make(map[wire.ArtifactRef]researchartifact.Evidence, len(seen))
	for installation, refs := range byInstallation {
		evidence, err := a.read(ctx, project, installation, refs)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			slog.WarnContext(ctx, "knowledge base: review Project deliverables", "installation", installation, "error", err)
			continue
		}
		for i, ref := range refs {
			results[wire.ArtifactRef{InstallationID: installation, ID: ref.ID, Revision: ref.Revision}] = evidence[i]
		}
	}
	return results, nil
}

func (l *library) reviewProject(ctx context.Context, input wire.ProjectScope) (wire.ProjectReview, error) {
	var review wire.ProjectReview
	if err := requireProject(input.Project); err != nil {
		return review, err
	}
	works, err := l.store.projectWork(ctx, input.Project)
	if err != nil {
		return review, err
	}
	evidence, err := l.artifacts.projectEvidence(ctx, input.Project, works)
	if err != nil {
		return review, err
	}

	// Read the catalog and check every citation against the same grants
	// after the providers answer. A material may have moved in the meantime.
	err = l.store.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		materials, err := l.store.summaries(ctx, input.Project)
		if err != nil {
			return err
		}
		review.Materials = materials
		cited := make(map[wire.ClaimRef]bool)
		for _, w := range works {
			if _, ok := evidence[w.saved.Artifact]; !ok {
				continue
			}
			for _, ref := range w.saved.Claims {
				cited[ref] = true
			}
		}
		claims, err := l.store.projectClaims(ctx, input.Project, cited)
		if err != nil {
			return err
		}
		views, err := l.store.reviewClaims(ctx, input.Project, claims, false)
		if err != nil {
			return err
		}
		byRevision := make(map[wire.ClaimRef]wire.ClaimRead, len(views))
		review.Claims = []wire.ClaimSummary{}
		for i, view := range views {
			byRevision[claims[i].ref] = view
			if !view.Superseded {
				review.Claims = append(review.Claims, view.ClaimSummary)
			}
		}
		review.Works = make([]wire.ListedWork, 0, len(works))
		for _, w := range works {
			result, ok := evidence[w.saved.Artifact]
			if !ok {
				review.Unread++
				continue
			}
			exact := make([]wire.ClaimRead, 0, len(w.saved.Claims))
			for _, ref := range w.saved.Claims {
				claim, ok := byRevision[ref]
				if !ok {
					return knowledge.ErrNotFound
				}
				exact = append(exact, claim)
			}
			view := w.review(exact, result)
			listed := wire.ListedWork{WorkSummary: view.WorkSummary}
			if view.Method != nil {
				listed.MethodName = view.Method.Name
			}
			if view.Evidence != nil {
				listed.DocumentTitle = view.Evidence.Title
			}
			review.Works = append(review.Works, listed)
		}
		return nil
	})
	return review, err
}
