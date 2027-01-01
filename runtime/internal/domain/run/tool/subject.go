package tool

import (
	json "encoding/json/v2"
	"fmt"
	"slices"
	"strings"
)

// The subject of an approval comes from the effective arguments. A script
// is approved for the same sorted set of Tools that it can call.
type ApprovalTarget struct {
	arguments Arguments
	value     string
	tools     []string
}

func (t ApprovalTarget) Arguments() Arguments { return t.arguments }

func (t ApprovalTarget) ScriptTools() []string { return slices.Clone(t.tools) }

func (t ApprovalTarget) Subject() string {
	if t.tools != nil {
		return strings.Join(t.tools, ", ")
	}
	return t.value
}

func (r Ref) ApprovalTarget(arguments Arguments) (ApprovalTarget, error) {
	target := ApprovalTarget{arguments: arguments}
	field := r.MatchField()
	switch field {
	case MatchCommand, MatchPath:
		var input struct {
			Command string `json:"command"`
			Path    string `json:"path"`
		}
		if err := json.Unmarshal([]byte(arguments.Canonical()), &input); err != nil {
			return ApprovalTarget{}, fmt.Errorf("%w: %s: %w", ErrInvalidArguments, field, err)
		}
		target.value = input.Path
		if field == MatchCommand {
			target.value = input.Command
		}
		if strings.TrimSpace(target.value) == "" {
			return ApprovalTarget{}, fmt.Errorf("tool: %q requires non-empty string argument %q: %w", r, field, ErrInvalidArguments)
		}
	case MatchTools:
		var declaration struct {
			Tools []string `json:"tools"`
		}
		if err := json.Unmarshal([]byte(arguments.Canonical()), &declaration); err != nil {
			return ApprovalTarget{}, fmt.Errorf("%w: run_script tools: %w", ErrInvalidArguments, err)
		}
		if len(declaration.Tools) == 0 || slices.Contains(declaration.Tools, "") {
			return ApprovalTarget{}, fmt.Errorf("%w: run_script requires the names of the tools it calls", ErrInvalidArguments)
		}
		slices.Sort(declaration.Tools)
		target.tools = slices.Compact(declaration.Tools)
	default:
		target.value = arguments.Canonical()
	}
	return target, nil
}
