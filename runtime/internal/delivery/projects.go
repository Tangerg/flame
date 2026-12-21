package delivery

import (
	"reflect"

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

	registry.command(MethodMeta{Name: projectsCreate, GoName: "CreateProject", Result: reflect.TypeFor[*protocol.Project]()}, atomicReplay((*Handler).commitCreateProject))

	registry.command(MethodMeta{
		Name: projectsUpdate, GoName: "UpdateProject",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound}, Result: reflect.TypeFor[*protocol.Project](),
	}, atomicReplay((*Handler).commitUpdateProject))
}
