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
		lines[index] = fmt.Sprintf("%d. [%s] %s (id: %s)", index+1, step.Status, step.Description, step.ID)
	}
	return strings.Join(lines, "\n")
}
