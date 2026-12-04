// Command generate derives Frame's portable model from Scope's declared JSON models.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/instant"
	"github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

type projection struct {
	imports      map[string]bool
	names        map[reflect.Type]string
	declarations bytes.Buffer
}

func main() {
	p := projection{imports: make(map[string]bool), names: make(map[reflect.Type]string)}
	for _, root := range []reflect.Type{
		reflect.TypeFor[chat.Request](), reflect.TypeFor[chat.Message](), reflect.TypeFor[chat.Response](),
		reflect.TypeFor[chat.ResponseDelta](), reflect.TypeFor[tool.Output](), reflect.TypeFor[content.Block](),
	} {
		p.project(root)
	}
	var src bytes.Buffer
	fmt.Fprintln(&src, "// Code generated from Scope's JSON wire models. DO NOT EDIT.\n\npackage scopewire\n\nimport (")
	var imports []string
	for pkg := range p.imports {
		imports = append(imports, pkg)
	}
	slices.Sort(imports)
	for _, pkg := range imports {
		fmt.Fprintln(&src, strconv.Quote(pkg))
	}
	fmt.Fprintln(&src, ")")
	src.Write(p.declarations.Bytes())
	formatted, err := format.Source(src.Bytes())
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("projection.generated.go", formatted, 0644); err != nil {
		panic(err)
	}
}

func (p *projection) project(t reflect.Type) string {
	switch t {
	case reflect.TypeFor[float64]():
		return "modelNumber"
	case reflect.TypeFor[[]byte]():
		return "string"
	case reflect.TypeFor[time.Time]():
		return p.named(reflect.TypeFor[instant.Timestamp]())
	}
	if t.Kind() == reflect.Pointer {
		return "*" + p.project(t.Elem())
	}
	if t.Name() == "" && t.Kind() == reflect.Slice {
		return "[]" + p.project(t.Elem())
	}
	if value.ValidateType(t) == nil {
		return p.named(t)
	}
	if name, ok := p.names[t]; ok {
		return name
	}
	model := t
	if native, ok := reflect.Zero(t).Interface().(jsonschema.Modeler); ok {
		model = reflect.TypeOf(native.JSONSchemaModel())
	}
	if model.Kind() != reflect.Struct {
		panic(fmt.Sprintf("undocumented Frame leaf representation for %v", t))
	}
	name := path.Base(t.PkgPath()) + t.Name() + "Wire"
	p.names[t] = name
	var fields strings.Builder
	for field := range model.Fields() {
		if field.IsExported() {
			fmt.Fprintf(&fields, "%s %s %#q\n", field.Name, p.project(field.Type), string(field.Tag))
		}
	}
	fmt.Fprintf(&p.declarations, "\ntype %s struct {\n%s}\n", name, &fields)
	return name
}

func (p *projection) named(t reflect.Type) string {
	if pkg := t.PkgPath(); pkg != "" {
		p.imports[pkg] = true
		return path.Base(pkg) + "." + t.Name()
	}
	return t.String()
}
