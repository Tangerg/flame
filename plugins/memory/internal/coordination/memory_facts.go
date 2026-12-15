package coordination

import (
	json "encoding/json/v2"
	"fmt"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
)

func decodeMemoryFacts(response string) ([]string, error) {
	var facts []string
	if err := json.Unmarshal([]byte(response), &facts); err != nil {
		return nil, agentmemory.ErrInvalidFacts.Wrap(fmt.Errorf("decode string array: %w", err))
	}
	if facts == nil {
		return nil, fmt.Errorf("%w: expected a string array, got null", agentmemory.ErrInvalidFacts)
	}
	return facts, nil
}
