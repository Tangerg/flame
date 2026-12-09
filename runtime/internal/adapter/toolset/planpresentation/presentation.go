package planpresentation

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
)

// Render spells each status as the model writes it in set_plan.
func Render(steps []plan.Step) string {
	lines := make([]string, len(steps))
	for index, step := range steps {
		lines[index] = fmt.Sprintf("%d. [%s] %s", index+1, step.Status, step.Description)
	}
	return strings.Join(lines, "\n")
}
