package runtimebinding

import (
	"crypto/sha256"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

// These requests have no continuation cursor, so accepting NextCursor would
// silently truncate the projection.
func requireCompletePage[T any](operation string, page *protocol.Page[T]) ([]T, error) {
	if page == nil {
		return nil, runtimeContractViolation("%s returned a nil page", operation)
	}
	if page.NextCursor != "" {
		return nil, runtimeContractViolation("%s returned an unusable continuation cursor", operation)
	}
	return page.Data, nil
}

func projectUniqueValues[Source any, Target any](
	operation string,
	values []Source,
	project func(Source) Target,
	identity func(Target) string,
) ([]Target, error) {
	return projectUniqueValuesFallible(operation, values, func(value Source) (Target, error) {
		return project(value), nil
	}, identity)
}

func projectUniqueValuesFallible[Source any, Target any](
	operation string,
	values []Source,
	project func(Source) (Target, error),
	identity func(Target) string,
) ([]Target, error) {
	projected := make([]Target, 0, len(values))
	for index, value := range values {
		row, err := project(value)
		if err != nil {
			return nil, runtimeContractViolation("%s item %d cannot be projected: %v", operation, index+1, err)
		}
		projected = append(projected, row)
	}
	if err := requireUniqueIdentities(operation, projected, identity); err != nil {
		return nil, err
	}
	return projected, nil
}

// A traversal retains a fingerprint per consumed cursor. Single-page reads only
// check that the reply advances beyond its request.
type cursorHistory map[[sha256.Size]byte]struct{}

func (h cursorHistory) checkNext(operation, current, next string) error {
	if next == "" {
		return nil
	}
	if h != nil && current != "" {
		h[sha256.Sum256([]byte(current))] = struct{}{}
	}
	if _, repeated := h[sha256.Sum256([]byte(next))]; repeated || next == current {
		return runtimeContractViolation("%s returned a cyclic continuation cursor", operation)
	}
	return nil
}

func protocolOptionalPositiveInt(value int) *int {
	if value == 0 {
		return nil
	}
	return &value
}
