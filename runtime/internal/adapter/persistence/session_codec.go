package persistence

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

const sessionInsertColumns = `id, title, title_search, workspace_id, project_id, parent_id, created_at, updated_at, provider, model, reasoning_effort, isolated, revision, max_model_calls`
const workspaceAddress = `(SELECT path FROM workspace_roots WHERE id=workspace_id)`
const sessionColumns = sessionInsertColumns + `, defaults_version, ` + workspaceAddress + `, (SELECT path_search FROM workspace_roots WHERE id=workspace_id)`

func rowToSession(scanner interface {
	Scan(dest ...any) error
}, extra ...any) (session.Session, error) {
	var (
		snapshot        session.Snapshot
		createdAtNanos  int64
		updatedAtNanos  int64
		isolatedInt     int64
		provider        string
		model           string
		reasoningEffort string
		workspacePath   sql.NullString
		titleSearch     string
		workspaceID     sql.NullString
		workspaceSearch sql.NullString
	)
	fields := []any{
		&snapshot.ID, &snapshot.Title, &titleSearch, &workspaceID, &snapshot.Project, &snapshot.ParentID,
		&createdAtNanos, &updatedAtNanos, &provider, &model, &reasoningEffort,
		&isolatedInt, &snapshot.Revision, &snapshot.Defaults.MaxModelCalls, &snapshot.Defaults.Version, &workspacePath, &workspaceSearch,
	}
	fields = append(fields, extra...)
	if err := scanner.Scan(fields...); err != nil {
		return session.Session{}, err
	}
	expectedTitleSearch, err := session.NormalizeCatalogText(snapshot.Title)
	if err != nil || titleSearch != expectedTitleSearch {
		return session.Session{}, fmt.Errorf("sqlite: Session %q has invalid title search material", snapshot.ID)
	}
	if workspaceID.Valid {
		expectedWorkspaceSearch, err := session.NormalizeCatalogText(workspacePath.String)
		if err != nil || !workspaceSearch.Valid || workspaceSearch.String != expectedWorkspaceSearch {
			return session.Session{}, fmt.Errorf("sqlite: Session %q has invalid workspace search material", snapshot.ID)
		}
		snapshot.Workspace, err = session.NewWorkspace(workspaceID.String, workspacePath.String)
		if err != nil {
			return session.Session{}, err
		}
	}
	snapshot.CreatedAt = time.Unix(0, createdAtNanos).UTC()
	snapshot.UpdatedAt = time.Unix(0, updatedAtNanos).UTC()
	snapshot.Isolated, err = boolFromInt(isolatedInt)
	if err != nil {
		return session.Session{}, fmt.Errorf("sqlite: Session isolation: %w", err)
	}
	selection, err := flamemodel.NewWithReasoningEffort(provider, model, reasoningEffort)
	if err != nil {
		return session.Session{}, err
	}
	snapshot.Defaults.Selection = selection
	value, err := session.Restore(snapshot)
	if err != nil {
		return session.Session{}, err
	}
	return value, nil
}

// A Session outside any Project stores NULL so the foreign key never names an
// empty identity.
func storedProject(id identity.ProjectID) any {
	if id.IsZero() {
		return nil
	}
	return id.String()
}
