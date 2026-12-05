package pagination

import (
	"crypto/sha256"
	"errors"
	"maps"
)

// Traversal follows opaque continuations for a single query. Its zero value
// starts at the first page. Use Clone before extending a shared prefix.
type Traversal struct {
	cursor string
	pages  int
	seen   map[[sha256.Size]byte]struct{}
}

func FromCursor(cursor string) Traversal { return Traversal{cursor: cursor} }

func (t Traversal) Cursor() string { return t.cursor }
func (t Traversal) Pages() int     { return t.pages }

func (t Traversal) Clone() Traversal {
	t.seen = maps.Clone(t.seen)
	return t
}

func (t *Traversal) Advance(next string) error {
	if t.pages > 0 && t.cursor == "" {
		return errors.New("pagination: traversal is complete")
	}
	if next == "" {
		t.seen = nil
	} else {
		if _, seen := t.seen[sha256.Sum256([]byte(next))]; seen || next == t.cursor {
			return errors.New("pagination: cyclic continuation cursor")
		}
		if t.cursor != "" {
			if t.seen == nil {
				t.seen = make(map[[sha256.Size]byte]struct{})
			}
			t.seen[sha256.Sum256([]byte(t.cursor))] = struct{}{}
		}
	}
	t.cursor = next
	t.pages++
	return nil
}
