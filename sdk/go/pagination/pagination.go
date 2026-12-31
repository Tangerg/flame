// Package pagination binds a continuation key to the query that produced it.
// Use the last sort key for live rows, or a revision and offset for a
// snapshot that rejects changes between pages.
package pagination

import (
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrInvalidCursor = errkind.New("pagination: cursor cannot continue this query")

var ErrInvalidCursorMaterial = errkind.New("pagination: cursor material is invalid")

var ErrCursorTooLarge = errors.New("pagination: cursor exceeds maximum size")

var ErrInvalidLimit = errors.New("pagination: page limit is invalid")

type Page[T any] struct {
	Rows       []T
	NextCursor string
}

type token struct {
	Query string   `json:"q"`
	Key   []string `json:"k"`
}

// A query can be larger than the entire cursor. Only its identity, including
// filter order and sort direction, is needed to continue.
func queryID(namespace string, filters []string) string {
	return identity.DigestStrings(append([]string{namespace}, filters...)...).String()
}

func Encode(namespace string, filters, key []string) (string, error) {
	if namespace == "" {
		return "", fmt.Errorf("%w: namespace is required", ErrInvalidCursorMaterial)
	}
	if len(key) == 0 {
		return "", fmt.Errorf("%w: key is required", ErrInvalidCursorMaterial)
	}
	if !rawMaterialFits(key) {
		return "", ErrCursorTooLarge
	}
	payload, err := json.Marshal(token{Query: queryID(namespace, filters), Key: key})
	if err != nil {
		return "", ErrInvalidCursorMaterial.Wrap(fmt.Errorf("encode: %w", err))
	}
	if base64.RawURLEncoding.EncodedLen(len(payload)) > identity.MaximumCursorCharacters {
		return "", ErrCursorTooLarge
	}
	return base64.RawURLEncoding.EncodeToString(payload), nil
}

func Decode(cursor, namespace string, filters []string) ([]string, error) {
	if namespace == "" {
		return nil, ErrInvalidCursor
	}
	if cursor == "" {
		return nil, nil
	}
	if len(cursor) > identity.MaximumCursorCharacters {
		return nil, ErrInvalidCursor.Wrap(ErrCursorTooLarge)
	}
	payload, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	var decoded token
	if err := json.Unmarshal(payload, &decoded, json.RejectUnknownMembers(true)); err != nil {
		return nil, ErrInvalidCursor
	}
	if len(decoded.Key) == 0 || decoded.Query != queryID(namespace, filters) {
		return nil, ErrInvalidCursor
	}
	return decoded.Key, nil
}

// Reject oversized input before allocating the encoded key. Escaping and
// base64 overhead count toward the final cursor limit too.
func rawMaterialFits(key []string) bool {
	remaining := identity.MaximumCursorCharacters - len(key)
	for _, k := range key {
		if len(k) > remaining {
			return false
		}
		remaining -= len(k)
	}
	return true
}

const (
	DefaultPageSize = 50
	MaximumPageSize = 500
)

func PageSize(value *int) (int, error) {
	if value == nil {
		return DefaultPageSize, nil
	}
	if *value <= 0 || *value > MaximumPageSize {
		return 0, fmt.Errorf("%w: expected a page size between 1 and %d", ErrInvalidLimit, MaximumPageSize)
	}
	return *value, nil
}

// The zero value leaves the page size to its owner.
type RequestedLimit struct{ value int }

func ParseLimit(value *int) (RequestedLimit, error) {
	if value == nil {
		return RequestedLimit{}, nil
	}
	if *value <= 0 {
		return RequestedLimit{}, fmt.Errorf("%w: must be greater than zero", ErrInvalidLimit)
	}
	return RequestedLimit{value: *value}, nil
}

func (l RequestedLimit) Resolve(ceiling int) (int, error) {
	if ceiling <= 0 {
		return 0, fmt.Errorf("%w: ceiling must be greater than zero", ErrInvalidLimit)
	}
	if l.value == 0 {
		return ceiling, nil
	}
	return min(l.value, ceiling), nil
}

func PageOf[T any](rows []T, limit int, namespace string, filters []string, nextKey func(T) []string) (Page[T], error) {
	if namespace == "" {
		return Page[T]{}, fmt.Errorf("%w: namespace is required", ErrInvalidCursorMaterial)
	}
	if limit <= 0 {
		return Page[T]{}, fmt.Errorf("%w: must be greater than zero", ErrInvalidLimit)
	}
	if len(rows) <= limit {
		return Page[T]{Rows: rows}, nil
	}
	if nextKey == nil {
		return Page[T]{}, fmt.Errorf("%w: next-key function is required", ErrInvalidCursorMaterial)
	}
	page := rows[:limit]
	nextCursor, err := Encode(namespace, filters, nextKey(page[len(page)-1]))
	if err != nil {
		return Page[T]{}, err
	}
	return Page[T]{
		Rows:       page,
		NextCursor: nextCursor,
	}, nil
}
