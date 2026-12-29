package sqljson

import (
	jsonv1 "encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/jsonschema"
)

// shapeOf identifies the JSON form of a type. Go names and descriptions are no
// part of it, because renaming a type does not change its documents.
func shapeOf(target reflect.Type) framevalue.Digest {
	var description shapeWriter
	description.add(target)
	return framevalue.Hash([]byte(description.String()))
}

type shapeWriter struct {
	strings.Builder
	enclosing []reflect.Type
}

func (w *shapeWriter) add(target reflect.Type) {
	encoding, err := framevalue.EncodingOf(target)
	if err != nil {
		panic(fmt.Errorf("sqljson: %s cannot be stored: %w", target, err))
	}
	model := encoding.Model
	switch model {
	case reflect.TypeFor[time.Time]():
		w.WriteString("time")
		return
	case reflect.TypeFor[jsonv1.Number]():
		w.WriteString("number")
		return
	case reflect.TypeFor[jsonschema.Schema]():
		w.WriteString("schema")
		return
	}
	switch model.Kind() {
	case reflect.Struct:
		w.object(model)
	case reflect.Map:
		w.WriteString("map ")
		w.add(model.Elem())
	case reflect.Slice, reflect.Array:
		if model.Kind() == reflect.Array {
			fmt.Fprintf(w, "%d ", model.Len())
		}
		if model.Elem() == reflect.TypeFor[byte]() {
			w.WriteString("bytes")
			return
		}
		w.WriteByte('[')
		w.add(model.Elem())
		w.WriteByte(']')
	case reflect.String:
		if encoding.Enum == nil {
			w.WriteString("string")
			return
		}
		fmt.Fprintf(w, "%q", slices.Sorted(slices.Values(encoding.Enum)))
	case reflect.Int:
		w.WriteString("int64")
	case reflect.Uint:
		w.WriteString("uint64")
	default:
		w.WriteString(model.Kind().String())
	}
}

// A type inside itself is written as its distance to the enclosing one.
func (w *shapeWriter) object(model reflect.Type) {
	if index := slices.Index(w.enclosing, model); index >= 0 {
		fmt.Fprintf(w, "^%d", len(w.enclosing)-index)
		return
	}
	w.enclosing = append(w.enclosing, model)
	fields := framevalue.Fields(model)
	slices.SortFunc(fields, func(a, b framevalue.Field) int { return strings.Compare(a.Name, b.Name) })
	w.WriteByte('{')
	for _, field := range fields {
		fmt.Fprintf(w, "%q", field.Name)
		if field.Optional {
			w.WriteByte('?')
		}
		w.WriteByte(':')
		w.add(field.Type)
		w.WriteByte(',')
	}
	w.WriteByte('}')
	w.enclosing = w.enclosing[:len(w.enclosing)-1]
}
