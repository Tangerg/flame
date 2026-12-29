package approval

import (
	"fmt"
	"path"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type SubjectType string

const (
	SubjectAll   SubjectType = "all"
	SubjectExact SubjectType = "exact"
	SubjectGlob  SubjectType = "glob"
)

// Metacharacters in a remembered invocation never widen it.
type Subject struct {
	WorkspaceID string
	Type        SubjectType
	Value       string
}

func (s Subject) Validate(field tool.MatchField) error {
	switch s.Type {
	case SubjectAll:
		if s.Value != "" || s.WorkspaceID != "" {
			return fmt.Errorf("%w: whole-tool subject cannot carry a value", ErrInvalidRule)
		}
	case SubjectExact, SubjectGlob:
		if s.Value == "" {
			return fmt.Errorf("%w: %s subject requires a value", ErrInvalidRule, s.Type)
		}
		if (field == tool.MatchPath || field == tool.MatchCommand) != (s.WorkspaceID != "") {
			return fmt.Errorf("%w: invalid workspace binding for %s", ErrInvalidRule, field)
		}
		switch field {
		case tool.MatchTools:
			names := strings.Split(s.Value, ", ")
			for index, name := range names {
				if !tool.ValidModelName(name) || (index > 0 && names[index-1] >= name) {
					return fmt.Errorf("%w: expected sorted distinct tool names", ErrInvalidRule)
				}
			}
		case tool.MatchArguments:
			if _, err := framevalue.ParseDigest(s.Value); err != nil {
				return fmt.Errorf("%w: invalid arguments digest", ErrInvalidRule)
			}
		}
		if s.Type == SubjectGlob {
			if field != tool.MatchPath {
				return fmt.Errorf("%w: only a path can use a glob", ErrInvalidRule)
			}
			if _, err := path.Match(s.Value, ""); err != nil {
				return fmt.Errorf("%w: invalid subject glob: %w", ErrInvalidRule, err)
			}
		}
	default:
		return fmt.Errorf("%w: unknown subject type %q", ErrInvalidRule, s.Type)
	}
	return nil
}

func (s Subject) matches(workspaceID, value string) bool {
	if value == "" && s.Type != SubjectAll {
		return false
	}
	if s.WorkspaceID != "" && s.WorkspaceID != workspaceID {
		return false
	}
	switch s.Type {
	case SubjectAll:
		return true
	case SubjectExact:
		return s.Value == value
	case SubjectGlob:
		// path.Match's * does not cross /; ** has no special meaning.
		ok, err := path.Match(s.Value, value)
		return err == nil && ok
	default:
		return false
	}
}
