package delivery

import (
	"context"
	"errors"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func wireProjectError(err error) error {
	switch {
	case errors.Is(err, project.ErrNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, project.ErrRevisionConflict):
		return protocol.NewFailure(protocol.ErrVersionConflict, "the project changed after it was read", err)
	case errors.Is(err, project.ErrNameRequired), errors.Is(err, project.ErrInstructionsTooLarge), errors.Is(err, project.ErrInvalid):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	default:
		return err
	}
}

func (h *handler) ListProjects(ctx context.Context, in protocol.ListProjectsRequest) (*protocol.Page[protocol.Project], error) {
	limit, position, err := h.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	page, err := h.Projects.ListPage(ctx, in.Archived, in.Search, position, limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	data := make([]protocol.Project, 0, len(page.Rows))
	for _, value := range page.Rows {
		data = append(data, *presentProject(value))
	}
	return protocol.NewPageWithCursor(data, h.pageCursor(ctx, page.NextCursor)), nil
}

func (h *handler) GetProject(ctx context.Context, in protocol.GetProjectRequest) (*protocol.Project, error) {
	id, err := wireIdentity("projectId", in.ProjectID, identity.ParseProject)
	if err != nil {
		return nil, err
	}
	value, err := h.Projects.Get(ctx, id)
	if err != nil {
		return nil, wireProjectError(err)
	}
	return presentProject(value), nil
}

func (h *handler) commitCreateProject(ctx context.Context, in protocol.CreateProjectRequest, outcome atomicOutcome) error {
	return wireProjectError(h.Projects.Create(ctx, in.Name, in.Instructions, outcome.project()))
}

func (h *handler) commitUpdateProject(ctx context.Context, in protocol.UpdateProjectRequest, outcome atomicOutcome) error {
	id, err := wireIdentity("projectId", in.ProjectID, identity.ParseProject)
	if err != nil {
		return err
	}
	revision, err := strconv.ParseUint(in.Version, 10, 64)
	if err != nil || strconv.FormatUint(revision, 10) != in.Version {
		return protocol.ErrVersionConflict
	}
	return wireProjectError(h.Projects.Update(ctx, id, revision, project.Patch{
		Name: in.Name, Instructions: in.Instructions, Archived: in.Archived,
	}, outcome.project()))
}

func presentProject(value project.Project) *protocol.Project {
	snapshot := value.Snapshot()
	return &protocol.Project{
		ID: snapshot.ID.String(), Name: snapshot.Name, Instructions: snapshot.Instructions,
		Archived: snapshot.Archived, CreatedAt: snapshot.CreatedAt, UpdatedAt: snapshot.UpdatedAt,
		Version: strconv.FormatUint(snapshot.Revision, 10),
	}
}
