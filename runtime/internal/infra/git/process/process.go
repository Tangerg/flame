// Commands always name their repository explicitly, so inherited GIT_* controls
// would make target and semantics ambiguous.
package process

import (
	"slices"
	"strings"
)

// Clearing the GIT_ namespace as a whole avoids a version-sensitive denylist.
func withoutGit(entries []string) []string {
	const gitVariablePrefix = "GIT_"
	return slices.DeleteFunc(slices.Clone(entries), func(entry string) bool {
		return len(entry) >= len(gitVariablePrefix) && strings.EqualFold(entry[:len(gitVariablePrefix)], gitVariablePrefix)
	})
}
