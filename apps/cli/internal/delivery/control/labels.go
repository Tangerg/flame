package control

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
)

const LabelGap = "  "

func JoinLabels(labels ...string) string {
	return strings.Join(slices.DeleteFunc(labels, func(label string) bool { return label == "" }), LabelGap)
}

// fitLabels leaves out the last labels rather than cut into one.
func fitLabels(joined string, width int) string {
	for text.Width(joined) > width {
		end := strings.LastIndex(joined, LabelGap)
		if end < 0 {
			break
		}
		joined = joined[:end]
	}
	return joined
}
