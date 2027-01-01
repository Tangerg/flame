package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	storedMethod = sqljson.New[wire.ResearchMethod]("method")
	methodSchema = `CREATE TABLE IF NOT EXISTS research_methods (
	project TEXT NOT NULL, version TEXT NOT NULL, ` + storedMethod.Definition() + `, PRIMARY KEY(project, version))`

	storedWork = sqljson.New[workVersion]("work")
	workSchema = `CREATE TABLE IF NOT EXISTS research_work (
	project TEXT NOT NULL, id TEXT NOT NULL, revision INTEGER NOT NULL, title TEXT NOT NULL,
	method_version TEXT NOT NULL, ` + storedWork.Definition() + `,
	FOREIGN KEY(project, method_version) REFERENCES research_methods(project, version),
	PRIMARY KEY (project, id, revision))`
)

var errWorkInvalid = errors.New("knowledge base: research work requires a title, a method, current claims and an exact project deliverable revision")

type workVersion struct {
	Claims   []wire.ClaimRef  `json:"claims"`
	Artifact wire.ArtifactRef `json:"artifact"`
	SHA256   string           `json:"sha256"`
}

func (l *library) readArtifact(ctx context.Context, project string, selected wire.ArtifactRef) (researchartifact.Evidence, error) {
	return callArtifact(ctx, l, selected.InstallationID, l.artifacts.methods.Read, researchartifact.Request{
		Project: project, ID: selected.ID, Revision: selected.Revision,
	})
}

func callArtifact[Input, Output any](ctx context.Context, l *library, installation string, method frame.TypedMethod[Input, Output], input Input) (result Output, err error) {
	for _, provider := range l.artifacts.providers {
		if string(provider.Source.InstallationID) == installation {
			return method.Query(ctx, provider.Service, input)
		}
	}
	return result, nil
}

func (l *library) acceptWork(ctx context.Context, invocation frame.Invocation, input wire.WorkAccept) (wire.WorkReceipt, error) {
	return pluginstorage.InvokeAfter(ctx, l.store.db, invocation, classify, func(ctx context.Context) (string, error) {
		return l.reviewWorkArtifact(ctx, input)
	}, func(ctx context.Context, digest string) (pluginstorage.CommandPlan[wire.WorkReceipt], error) {
		return l.store.prepareWork(ctx, input, digest)
	})
}

func (l *library) reviewWorkArtifact(ctx context.Context, request wire.WorkAccept) (string, error) {
	if err := requireHuman(ctx); err != nil {
		return "", err
	}
	if err := requireProject(request.Project); err != nil {
		return "", err
	}
	if _, err := identity.ParseInstallation(request.Artifact.InstallationID); err != nil ||
		strings.TrimSpace(request.Title) == "" || strings.TrimSpace(request.Method.Name) == "" || strings.TrimSpace(request.Method.Instructions) == "" {
		return "", errWorkInvalid
	}
	evidence, err := l.readArtifact(ctx, request.Project, request.Artifact)
	if err != nil {
		return "", err
	}
	if !evidence.Available {
		return "", errWorkInvalid
	}
	if evidence.Head != request.Artifact.Revision {
		return "", knowledge.ErrRevisionConflict
	}
	return evidence.AcceptedSHA256, nil
}

func (s *store) prepareWork(ctx context.Context, input wire.WorkAccept, documentSHA string) (pluginstorage.CommandPlan[wire.WorkReceipt], error) {
	var empty pluginstorage.CommandPlan[wire.WorkReceipt]
	db := s.db.Executor(ctx)
	var head, count int64
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(revision),0) FROM research_work WHERE project=? AND id=?`, input.Project, input.ID).Scan(&head); err != nil {
		return empty, err
	}
	if head != input.ExpectedRevision {
		return empty, knowledge.ErrRevisionConflict
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM research_work WHERE project=?`, input.Project).Scan(&count); err != nil {
		return empty, err
	}
	if count >= 256 {
		return empty, knowledge.ErrCapacity
	}
	claims := make([]claimRecord, 0, len(input.Claims))
	seen := map[string]bool{}
	for _, ref := range input.Claims {
		if seen[ref.ID] {
			return empty, errWorkInvalid
		}
		seen[ref.ID] = true
		claim, _, err := s.selectClaim(ctx, input.Project, ref.ID, 0)
		if err != nil {
			return empty, err
		}
		if claim.revision != ref.Revision {
			return empty, knowledge.ErrRevisionConflict
		}
		claims = append(claims, claim)
	}
	views, err := s.reviewClaims(ctx, input.Project, claims, false)
	if err != nil {
		return empty, err
	}
	for _, claim := range views {
		if claim.State != wire.ClaimCurrent {
			return empty, knowledge.ErrRevisionConflict
		}
	}
	method, err := framevalue.EncodeJSON(input.Method)
	if err != nil {
		return empty, err
	}
	version := method.Digest().String()
	return pluginstorage.NewCommandPlan(wire.WorkReceipt{ID: input.ID, Revision: head + 1, MethodVersion: version}, func(ctx context.Context) error {
		db := s.db.Executor(ctx)
		if _, err := db.ExecContext(ctx, `INSERT INTO research_methods(project,version,method) VALUES(?,?,?)
			ON CONFLICT(project,version) DO NOTHING`, input.Project, version, storedMethod.Of(input.Method)); err != nil {
			return err
		}
		_, err := db.ExecContext(ctx, `INSERT INTO research_work(project,id,revision,title,method_version,work)
			VALUES(?,?,?,?,?,?)`, input.Project, input.ID, head+1, input.Title, version, storedWork.Of(workVersion{Claims: input.Claims, Artifact: input.Artifact, SHA256: documentSHA}))
		return err
	})
}

func (l *library) readWork(ctx context.Context, input wire.WorkRead) (wire.WorkView, error) {
	if err := requireProject(input.Project); err != nil {
		return wire.WorkView{}, err
	}
	// Select the immutable work revision first. The artifact call may outlive
	// a material's Project grant, so resolve all citations after it returns.
	var saved workVersion
	var title string
	var method wire.ResearchMethod
	view := wire.WorkView{State: "current"}
	view.ID = input.ID
	err := l.store.db.Read(ctx, func(reader framesqlite.Reader) error {
		return reader.QueryRowContext(ctx, `SELECT w.revision,w.title,w.method_version,w.work,m.method
			FROM research_work w JOIN research_methods m ON m.project=w.project AND m.version=w.method_version
			WHERE w.project=? AND w.id=? AND (?=0 OR w.revision=?)
			ORDER BY w.revision DESC LIMIT 1`, input.Project, input.ID, input.Revision, input.Revision).
			Scan(&view.Revision, &title, &view.MethodVersion, storedWork.Into(&saved), storedMethod.Into(&method))
	})
	if errors.Is(err, sql.ErrNoRows) {
		return wire.WorkView{}, knowledge.ErrNotFound
	}
	if err != nil {
		return wire.WorkView{}, err
	}
	evidence, err := l.readArtifact(ctx, input.Project, saved.Artifact)
	if err != nil {
		return wire.WorkView{}, err
	}

	var hidden bool
	err = l.store.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		claims := make([]claimRecord, 0, len(saved.Claims))
		for _, ref := range saved.Claims {
			exact, latest, err := l.store.selectClaim(ctx, input.Project, ref.ID, ref.Revision)
			if err != nil {
				return err
			}
			if !latest {
				view.State = "recheck"
			}
			claims = append(claims, exact)
		}
		reviewed, err := l.store.reviewClaims(ctx, input.Project, claims, true)
		if err != nil {
			return err
		}
		view.Claims = reviewed
		for _, claim := range reviewed {
			if claim.State != wire.ClaimCurrent {
				view.State = "recheck"
			}
			hidden = hidden || claim.State == wire.ClaimUnavailable
		}
		return nil
	})
	if err != nil {
		return wire.WorkView{}, err
	}
	if hidden {
		return view, nil
	}
	view.Title, view.Method = title, &method
	if !evidence.Available || evidence.AcceptedSHA256 != saved.SHA256 {
		view.State = "recheck"
		return view, nil
	}
	if evidence.Head != saved.Artifact.Revision {
		view.State = "recheck"
	}
	view.Artifact, view.Evidence = &saved.Artifact, &evidence
	return view, nil
}

func (s *store) listWork(ctx context.Context, input wire.ProjectScope) ([]wire.WorkReceipt, error) {
	result := []wire.WorkReceipt{}
	if err := requireProject(input.Project); err != nil {
		return result, err
	}
	err := s.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		rows, err := s.db.Executor(ctx).QueryContext(ctx, `SELECT w.id,w.revision,w.method_version FROM research_work w
			WHERE w.project=? AND w.revision=(SELECT MAX(h.revision) FROM research_work h WHERE h.project=w.project AND h.id=w.id)
			ORDER BY w.rowid DESC`, input.Project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var work wire.WorkReceipt
			if err := rows.Scan(&work.ID, &work.Revision, &work.MethodVersion); err != nil {
				return err
			}
			result = append(result, work)
		}
		return rows.Err()
	})
	return result, err
}
