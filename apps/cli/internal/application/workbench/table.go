package workbench

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/sqljson"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Table describes one kind of document that a Storage keeps.
type Table struct {
	Name string
	// Shape identifies the form of the documents. Storage with documents of
	// another shape belongs to another version.
	Shape string
}

// Row is one document. A row without a document is removed.
type Row struct {
	Table, Key, Document string
}

type Storage interface {
	// Load visits the rows of a table. The visitor must not use the storage.
	Load(table string, visit func(key, document string) error) error
	// Commit stores all rows or none.
	Commit(rows ...Row) error
	Close() error
}

type storedTable interface {
	definition() Table
	load(Storage) error
}

// table holds the documents of one kind. They are never changed in place, so
// readers share them.
type table[V any] struct {
	name  string
	check func(key string, value V) error
	rows  map[string]V
}

func newTable[V any](name string, check func(key string, value V) error) table[V] {
	return table[V]{name: name, check: check, rows: make(map[string]V)}
}

func (t *table[V]) definition() Table { return Table{Name: t.name, Shape: sqljson.Shape[V]()} }

func (t *table[V]) load(storage Storage) error {
	return storage.Load(t.name, func(key, document string) error {
		value, err := t.decode(key, document)
		if err != nil {
			return fmt.Errorf("%s %s: %w", t.name, key, err)
		}
		t.rows[key] = value
		return nil
	})
}

func (t *table[V]) decode(key, document string) (V, error) {
	var value V
	parsed, err := framevalue.ParseJSON([]byte(document))
	if err == nil {
		err = parsed.Decode(&value)
	}
	if err == nil {
		err = t.check(key, value)
	}
	return value, err
}

// put keeps what a later process will read, so no value is accepted that could
// not be read again.
func (t *table[V]) put(c *change, key string, value V) error {
	document, err := framevalue.EncodeJSON(value)
	if err != nil {
		return fmt.Errorf("%s %s: %w", t.name, key, err)
	}
	kept, err := t.decode(key, document.String())
	if err != nil {
		return fmt.Errorf("%s %s: %w", t.name, key, err)
	}
	c.rows = append(c.rows, Row{Table: t.name, Key: key, Document: document.String()})
	c.then(func() { t.rows[key] = kept })
	return nil
}

func (t *table[V]) remove(c *change, key string) {
	if _, found := t.rows[key]; !found {
		return
	}
	c.rows = append(c.rows, Row{Table: t.name, Key: key})
	c.then(func() { delete(t.rows, key) })
}

// change collects what one operation does to the documents. Reads see it only
// after it has been stored.
type change struct {
	rows      []Row
	published []func()
}

func (c *change) then(publish func()) { c.published = append(c.published, publish) }

// sequence keeps documents in the order in which they were added.
type sequence[V any] struct {
	table[V]
	keys []string
	last uint64
}

func (s *sequence[V]) load(storage Storage) error {
	if err := s.table.load(storage); err != nil {
		return err
	}
	s.keys = slices.Sorted(maps.Keys(s.rows))
	if len(s.keys) == 0 {
		return nil
	}
	last, err := strconv.ParseUint(s.keys[len(s.keys)-1], 10, 64)
	if err != nil {
		return fmt.Errorf("%s: %w", s.name, err)
	}
	s.last = last
	return nil
}

func (s *sequence[V]) add(c *change, value V) (string, error) {
	s.last++
	key := fmt.Sprintf("%016d", s.last)
	if err := s.put(c, key, value); err != nil {
		return "", err
	}
	c.then(func() { s.keys = append(s.keys, key) })
	return key, nil
}

func (s *sequence[V]) drop(c *change, key string) {
	s.remove(c, key)
	c.then(func() { s.keys = slices.DeleteFunc(s.keys, func(kept string) bool { return kept == key }) })
}

// outbox keeps one command per session until its end is known.
type outbox[V interface{ Is(mutation.CommandID) bool }] struct {
	table[V]
	noun string
}

func (o *outbox[V]) stage(c *change, key string, pending V) error {
	if _, occupied := o.rows[key]; occupied {
		return fmt.Errorf("another %s is already pending", o.noun)
	}
	return o.put(c, key, pending)
}

// retire leaves a later command alone.
func (o *outbox[V]) retire(c *change, key string, id mutation.CommandID) (V, bool) {
	pending, found := o.rows[key]
	if !found || !pending.Is(id) {
		var none V
		return none, false
	}
	o.remove(c, key)
	return pending, true
}
