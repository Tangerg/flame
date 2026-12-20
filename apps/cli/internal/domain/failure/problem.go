package failure

import (
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func Message(problem *protocol.FailureData, fallback string) string {
	if problem == nil {
		return fallback
	}
	return problem.Message
}

func String(problem *protocol.FailureData) string {
	if problem == nil {
		return ""
	}
	parts := []string{problem.Code}
	if problem.Message != problem.Code {
		parts[0] += ": " + problem.Message
	}
	if problem.Field != "" {
		parts = append(parts, "field "+problem.Field)
	}
	if problem.RetryAfterMS > 0 {
		parts = append(parts, fmt.Sprintf("retry after %s", time.Duration(problem.RetryAfterMS)*time.Millisecond))
	}
	return strings.Join(parts, "; ")
}
