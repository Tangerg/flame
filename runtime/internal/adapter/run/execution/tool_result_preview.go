package execution

import (
	"fmt"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
)

func renderToolResultPreview(body, id string, previewBytes int) string {
	return toolResultPreview(body, id, 0, previewBytes)
}

// offsetBytes places a block inside the stored result, so the marker's offset
// points read_tool_result at the omitted bytes themselves.
func renderToolResultRangePreview(body, id string, offsetBytes, previewBytes int) string {
	return toolResultPreview(body, id, offsetBytes, previewBytes)
}

func toolResultPreview(body, id string, offsetBytes, previewBytes int) string {
	head, tailStart := modeladapter.HeadTailCut(body, previewBytes)
	marker := fmt.Sprintf(
		"\n\n…[%d bytes omitted. Read them with %s {\"result_id\":\"%s\",\"offset_bytes\":%d}.]…\n\n",
		tailStart-head, toolResultReaderName, id, offsetBytes+head,
	)
	return body[:head] + marker + body[tailStart:]
}
