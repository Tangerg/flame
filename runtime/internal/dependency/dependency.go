package dependency

import (
	"fmt"
	"maps"
	"slices"

	"github.com/samber/lo"
)

// Set maps what a constructor calls each collaborator to the value it was given.
type Set map[string]any

// Require rejects a nil collaborator while the caller that forgot it is still on
// the stack. An interface that holds a nil pointer counts as nil.
func Require(owner string, set Set) error {
	for _, name := range slices.Sorted(maps.Keys(set)) {
		if lo.IsNil(set[name]) {
			return fmt.Errorf("%s: %s is required", owner, name)
		}
	}
	return nil
}
