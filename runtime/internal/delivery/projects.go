package delivery

import (
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	projectsList   Name = "projects.list"
	projectsGet    Name = "projects.get"
	projectsCreate Name = "projects.create"
	projectsUpdate Name = "projects.update"
)

func registerProjects(registry *Registry) {
	registerProjectBackground(registry)
	registry.query(MethodMeta{Name: projectsList, GoName: "ListProjects"},
		(*Handler).ListProjects)

	registry.query(MethodMeta{
		Name: projectsGet, GoName: "GetProject",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, (*Handler).GetProject)

	registry.command[*protocol.Project](MethodMeta{Name: projectsCreate, GoName: "CreateProject"}, atomicReplay((*Handler).commitCreateProject))

	registry.command[*protocol.Project](MethodMeta{
		Name: projectsUpdate, GoName: "UpdateProject",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound},
	}, atomicReplay((*Handler).commitUpdateProject))
}
