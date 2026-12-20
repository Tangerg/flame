package tool

import (
	json "encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
)

func (r Ref) ApprovalSubject(arguments Arguments) (string, error) {
	var field string
	switch r.MatchField() {
	case MatchCommand:
		field = string(MatchCommand)
	case MatchPath:
		field = string(MatchPath)
	case MatchTools:
		// A remembered script approval covers exactly the Tools it named.
		names, err := ScriptToolNames(arguments)
		if err != nil {
			return "", err
		}
		return strings.Join(names, ", "), nil
	default:
		return arguments.Canonical(), nil
	}
	subject, ok := arguments.StringField(field)
	if !ok || strings.TrimSpace(subject) == "" {
		return "", fmt.Errorf("tool: %q requires non-empty string argument %q: %w", r, field, ErrInvalidArguments)
	}
	return subject, nil
}

// ScriptToolNames returns the distinct Tools a run_script call declares, sorted
// so that one set has one approval subject.
func ScriptToolNames(arguments Arguments) ([]string, error) {
	var input builtincontract.ScriptArguments
	if err := json.Unmarshal([]byte(arguments.Canonical()), &input); err != nil {
		return nil, fmt.Errorf("%w: run_script tools: %w", ErrInvalidArguments, err)
	}
	if len(input.Tools) == 0 || slices.Contains(input.Tools, "") {
		return nil, fmt.Errorf("%w: run_script requires the names of the tools it calls", ErrInvalidArguments)
	}
	return slices.Compact(slices.Sorted(slices.Values(input.Tools))), nil
}
