package model

import (
	"mime"
	"strings"
)

// Text attachments retain their original bytes in history and become text
// parts for the model. Binary media require a supported input modality.
func IsTextAttachment(value string) bool {
	kind, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	if strings.HasPrefix(kind, "text/") {
		return true
	}
	switch kind {
	case "application/json", "application/xml", "application/javascript", "application/toml", "application/yaml", "application/x-yaml", "application/x-ndjson":
		return true
	}
	return strings.HasPrefix(kind, "application/") && (strings.HasSuffix(kind, "+json") || strings.HasSuffix(kind, "+xml") || strings.HasSuffix(kind, "+yaml"))
}
