// Package sqljson keeps a Go value as one JSON document in a SQLite column.
//
// The shape of the documents is part of the column's definition, and so of the
// schema by which a program recognizes its database. A database whose documents
// have another shape is refused when it is opened, not when one of them is read.
package sqljson

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json/jsontext"
	"fmt"
	"reflect"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Column always holds a T.
type Column[T any] struct {
	name  string
	shape framevalue.Digest
}

// New panics unless T has one portable JSON shape.
func New[T any](name string) Column[T] {
	return Column[T]{name: name, shape: shapeOf(reflect.TypeFor[T]())}
}

// Shape identifies the documents of a T. A program whose documents are stored by
// a library names a constraint of its own schema after it.
func Shape[T any]() string { return shapeOf(reflect.TypeFor[T]()).String() }

// Definition declares the column in CREATE TABLE.
func (c Column[T]) Definition() string { return c.define("NOT NULL ") }

// The constraint is named after the shape because a comment would not be part
// of the schema's identity.
func (c Column[T]) define(null string) string {
	return fmt.Sprintf(`%[1]s TEXT %[2]sCONSTRAINT "%[1]s %[3]s" CHECK(json_valid(%[1]s))`, c.name, null, c.shape)
}

// Of is the argument that stores a value. A value that could not be read again
// is refused.
func (c Column[T]) Of(value T) driver.Valuer { return argument[T]{column: c.name, value: &value} }

// Into is the destination that reads a value.
func (c Column[T]) Into(target *T) sql.Scanner { return destination[T]{column: c.name, target: target} }

// Optional holds a T or NULL.
type Optional[T any] struct{ column Column[T] }

// OrNull is the column where a row may have no value, or a join no row.
func (c Column[T]) OrNull() Optional[T] { return Optional[T]{column: c} }

func (o Optional[T]) Definition() string { return o.column.define("") }

func (o Optional[T]) Of(value *T) driver.Valuer {
	return argument[T]{column: o.column.name, value: value}
}

func (o Optional[T]) Into(target **T) sql.Scanner {
	return optionalDestination[T]{column: o.column, target: target}
}

// Snapshot returns the canonical document and the independent value a reader
// will recover from it. A cache can publish that value once the write commits.
func Snapshot[T any](value T) (document string, stored T, err error) {
	encoded, err := framevalue.EncodeJSON(value)
	if err != nil {
		return "", stored, err
	}
	if err := encoded.Decode(&stored); err != nil {
		return "", stored, err
	}
	return encoded.String(), stored, nil
}

type argument[T any] struct {
	column string
	value  *T
}

func (a argument[T]) Value() (driver.Value, error) {
	if a.value == nil {
		return nil, nil
	}
	document, _, err := Snapshot(*a.value)
	if err != nil {
		return nil, fmt.Errorf("sqljson: encode %s: %w", a.column, err)
	}
	return document, nil
}

type destination[T any] struct {
	column string
	target *T
}

func (d destination[T]) Scan(source any) error {
	text, ok := source.(string)
	if !ok {
		return fmt.Errorf("sqljson: %s holds %T instead of a document", d.column, source)
	}
	return framevalue.DecodeValue(jsontext.Value(text), d.target, d.column)
}

type optionalDestination[T any] struct {
	column Column[T]
	target **T
}

func (d optionalDestination[T]) Scan(source any) error {
	if source == nil {
		*d.target = nil
		return nil
	}
	value := new(T)
	if err := d.column.Into(value).Scan(source); err != nil {
		return err
	}
	*d.target = value
	return nil
}
