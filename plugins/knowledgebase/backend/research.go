package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var (
	storedClaim    = sqljson.New[claimVersion]("claim")
	researchSchema = `CREATE TABLE IF NOT EXISTS research_claims (project TEXT NOT NULL, id TEXT NOT NULL, revision INTEGER NOT NULL, ` + storedClaim.Definition() + `, PRIMARY KEY(project, id, revision))`
)

var errClaimInvalid = errors.New("knowledge base: a statement, reason and valid material citations are required")

type claimVersion struct {
	Statement  string                  `json:"statement"`
	Reason     string                  `json:"reason"`
	Citations  []wire.MaterialCitation `json:"citations"`
	AcceptedAt time.Time               `json:"acceptedAt"`
}

type claimRecord struct {
	id       string
	revision int64
	value    claimVersion
}

func (s *store) selectClaim(ctx context.Context, project, id string, revision int64) (claimRecord, bool, error) {
	c := claimRecord{id: id}
	var latest bool
	err := s.db.Executor(ctx).QueryRowContext(ctx,
		`SELECT r.revision,r.claim,r.revision=(SELECT MAX(revision) FROM research_claims WHERE project=r.project AND id=r.id)
		 FROM research_claims r WHERE r.project=? AND r.id=? AND (?=0 OR r.revision=?) ORDER BY r.revision DESC LIMIT 1`,
		project, id, revision, revision).Scan(&c.revision, storedClaim.Into(&c.value), &latest)
	if errors.Is(err, sql.ErrNoRows) {
		return claimRecord{}, false, knowledge.ErrNotFound
	}
	return c, latest, err
}

type materialRevision struct {
	id       string
	revision int64
}

type citationCheck struct {
	claim *wire.ClaimRead
	ref   *wire.MaterialCitation
	index int
}

func (s *store) reviewSource(ctx context.Context, project string, key materialRevision, checks []citationCheck) error {
	current, original, err := s.resolveSource(ctx, project, key.id, key.revision)
	if errors.Is(err, knowledge.ErrNotFound) {
		for _, check := range checks {
			check.claim.State = wire.ClaimUnavailable
		}
		return nil
	}
	if err != nil {
		return err
	}
	content := original.Content()
	cited := knowledge.IndexPages(knowledge.SourcePages(content.Text))
	var latest *knowledge.Lines
	if current.Revision() != original.Revision() {
		latest = knowledge.IndexPages(knowledge.SourcePages(current.Content().Text))
	}
	for _, check := range checks {
		before, valid := check.ref.Excerpt(cited)
		if !valid {
			return errClaimInvalid
		}
		var changed bool
		if latest != nil {
			after, present := check.ref.Excerpt(latest)
			changed = !present || before != after
		}
		if changed && check.claim.State == wire.ClaimCurrent {
			check.claim.State = wire.ClaimRecheck
		}
		if check.claim.Evidence != nil {
			check.claim.Evidence[check.index] = wire.ClaimEvidence{
				MaterialCitation: *check.ref, Title: content.Title, Source: content.Source,
				Excerpt: before, NeedsRecheck: changed,
			}
		}
	}
	return nil
}

// Review citations together within one project snapshot. Grouping by revision
// lets all selections share a page index without caching the whole library.
func (s *store) reviewClaims(ctx context.Context, project string, claims []claimRecord, details bool) ([]wire.ClaimRead, error) {
	var visible map[string]int64
	if !details && len(claims) > 0 {
		var err error
		visible, err = s.visibleRevisions(ctx, project)
		if err != nil {
			return nil, err
		}
	}
	views := make([]wire.ClaimRead, len(claims))
	pending := make(map[materialRevision][]citationCheck)
	for i, c := range claims {
		v := &views[i]
		v.ID, v.Revision, v.AcceptedAt = c.id, c.revision, c.value.AcceptedAt
		v.State = wire.ClaimCurrent
		if details {
			v.Evidence = make([]wire.ClaimEvidence, len(c.value.Citations))
		} else if slices.ContainsFunc(c.value.Citations, func(ref wire.MaterialCitation) bool { return visible[ref.DocumentID] == 0 }) {
			v.State = wire.ClaimUnavailable
			continue
		}
		for j := range c.value.Citations {
			ref := &c.value.Citations[j]
			// Acceptance already checked every selection at the cited revision.
			if details || visible[ref.DocumentID] != ref.Revision {
				key := materialRevision{ref.DocumentID, ref.Revision}
				pending[key] = append(pending[key], citationCheck{v, ref, j})
			}
		}
	}
	for key, checks := range pending {
		if err := s.reviewSource(ctx, project, key, checks); err != nil {
			return nil, err
		}
	}
	// The statement and reason may quote any revoked passage.
	for i := range views {
		v := &views[i]
		if v.State == wire.ClaimUnavailable {
			v.Evidence = []wire.ClaimEvidence{}
			continue
		}
		v.Statement, v.Reason = claims[i].value.Statement, claims[i].value.Reason
	}
	return views, nil
}

func (s *store) acceptClaim(ctx context.Context, input wire.ClaimAcceptInput) (pluginstorage.CommandPlan[wire.ClaimReceipt], error) {
	var empty pluginstorage.CommandPlan[wire.ClaimReceipt]
	if err := requireHuman(ctx); err != nil {
		return empty, err
	}
	if err := requireProject(input.Project); err != nil {
		return empty, err
	}
	if strings.TrimSpace(input.Statement) == "" || strings.TrimSpace(input.Reason) == "" || len(input.Citations) == 0 {
		return empty, errClaimInvalid
	}
	connection := s.db.Executor(ctx)
	var head int64
	if err := connection.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(revision),0) FROM research_claims WHERE project=? AND id=?`, input.Project, input.ID).Scan(&head); err != nil {
		return empty, err
	}
	if head != input.ExpectedRevision {
		return empty, knowledge.ErrRevisionConflict
	}
	var count int
	if err := connection.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM research_claims WHERE project=?`, input.Project).Scan(&count); err != nil {
		return empty, err
	}
	if count >= 128 {
		return empty, knowledge.ErrCapacity
	}
	newVersion := claimVersion{Statement: input.Statement, Reason: input.Reason, Citations: input.Citations, AcceptedAt: time.Now().UTC()}
	candidate := claimRecord{input.ID, head + 1, newVersion}
	views, err := s.reviewClaims(ctx, input.Project, []claimRecord{candidate}, true)
	if err != nil {
		return empty, err
	}
	switch views[0].State {
	case wire.ClaimUnavailable:
		return empty, knowledge.ErrNotFound
	case wire.ClaimRecheck:
		return empty, knowledge.ErrRevisionConflict
	}
	for _, citation := range views[0].Evidence {
		if strings.TrimSpace(citation.Excerpt) == "" {
			return empty, errClaimInvalid
		}
	}
	return pluginstorage.NewCommandPlan(wire.ClaimReceipt{ID: input.ID, Revision: head + 1, AcceptedAt: newVersion.AcceptedAt}, func(ctx context.Context) error {
		_, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO research_claims(project,id,revision,claim) VALUES(?,?,?,?)`,
			input.Project, input.ID, head+1, storedClaim.Of(newVersion))
		return err
	})
}

func (s *store) readClaim(ctx context.Context, input wire.ClaimReadInput) (result wire.ClaimRead, err error) {
	if err := requireProject(input.Project); err != nil {
		return result, err
	}
	err = s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		c, _, err := s.selectClaim(ctx, input.Project, input.ID, input.Revision)
		if err != nil {
			return err
		}
		views, err := s.reviewClaims(ctx, input.Project, []claimRecord{c}, true)
		if err != nil {
			return err
		}
		result = views[0]
		return nil
	})
	return result, err
}

func (s *store) listClaims(ctx context.Context, input wire.ProjectScope) ([]wire.ClaimSummary, error) {
	if err := requireProject(input.Project); err != nil {
		return nil, err
	}
	var result []wire.ClaimSummary
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		rows, err := s.db.Executor(ctx).QueryContext(ctx,
			`SELECT r.id, r.revision, r.claim FROM research_claims r JOIN
			 (SELECT id, MAX(revision) AS revision FROM research_claims WHERE project=? GROUP BY id) h
			 ON r.id=h.id AND r.revision=h.revision WHERE r.project=? ORDER BY r.id`, input.Project, input.Project)
		if err != nil {
			return err
		}
		defer rows.Close()
		var claims []claimRecord
		for rows.Next() {
			var c claimRecord
			if err := rows.Scan(&c.id, &c.revision, storedClaim.Into(&c.value)); err != nil {
				return err
			}
			claims = append(claims, c)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		views, err := s.reviewClaims(ctx, input.Project, claims, false)
		if err != nil {
			return err
		}
		result = make([]wire.ClaimSummary, len(views))
		for i := range views {
			result[i] = views[i].ClaimSummary
		}
		return nil
	})
	return result, err
}
