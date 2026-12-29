package main

import (
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/delivery/dispatch"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/wiregen"
)

type bundle struct {
	Schema  string                     `json:"$schema"`
	Title   string                     `json:"title"`
	Version string                     `json:"protocolVersion"`
	Defs    map[string]*wiregen.Schema `json:"$defs"`
}

func walkWireTypes(registry *delivery.Registry, shapes *dispatch.Shapes) *schemaSet {
	contracts := toolset.PresentationContracts()
	methods := registry.Metas()
	set := newSchemaSet(shapes, methods)
	set.walk(reflect.TypeFor[protocol.CommandIn]())
	httpContract := runtimehttp.Contract()
	for _, enum := range httpContract.Enums {
		set.registerEnum(enum.Type, enum.Values)
	}
	for _, endpoint := range httpContract.Endpoints {
		if endpoint.ResponseType != nil {
			set.walk(endpoint.ResponseType)
		}
	}
	for _, contract := range contracts {
		for enumType, values := range contract.EnumValues {
			set.registerEnum(enumType, values)
		}
		set.walk(contract.ResultType)
	}
	for _, meta := range methods {
		set.walk(meta.Params)
		set.walk(meta.Result)
	}
	for _, notification := range set.notifications() {
		set.walk(notification.ParamsType)
	}
	// Walked again so a spec for an unreachable type fails loudly instead of silently
	// describing nothing.
	for _, union := range shapes.Unions() {
		set.walk(union.GoType)
	}
	for _, constraint := range shapes.Constraints() {
		set.walk(constraint.GoType)
	}
	for _, carried := range shapes.Carried() {
		set.walk(carried.GoType)
	}
	return set
}

func newBundle(set *schemaSet) bundle {
	return bundle{
		Schema: wiregen.SchemaDialect,
		Title:  "Flame Runtime Protocol wire types",
		Defs:   set.Definitions(),
	}
}
