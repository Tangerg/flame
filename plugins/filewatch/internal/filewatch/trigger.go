package filewatch

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/jsonschema"
)

const (
	maxPaths              = 32
	maxTitleLength        = 200
	maxWorkspaceLength    = 4096
	maxPathLength         = 4096
	maxInstructionsLength = 16384
)

var (
	ErrInvalid  = errkind.New("filewatch: invalid trigger")
	ErrRevision = errors.New("filewatch: configuration revision differs")
	ErrCapacity = errors.New("filewatch: pending observation capacity reached")
	ErrNotFound = errors.New("filewatch: observation not found")
)

type Draft struct {
	WorkspaceID     string   `json:"workspaceId" jsonschema:"minLength=1"`
	ProjectID       string   `json:"projectId,omitempty"`
	Title           string   `json:"title" jsonschema:"minLength=1"`
	Workspace       string   `json:"workspace" jsonschema:"minLength=1"`
	Paths           []string `json:"paths" jsonschema:"minItems=1,uniqueItems=true"`
	Instructions    string   `json:"instructions" jsonschema:"minLength=1"`
	TargetSessionID string   `json:"targetSessionId,omitempty"`
	Provider        string   `json:"provider,omitempty" jsonschema:"minLength=1"`
	Model           string   `json:"model,omitempty" jsonschema:"minLength=1"`
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
}

func (Draft) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"title":        {MaxLength: new(uint64(maxTitleLength))},
		"workspace":    {MaxLength: new(uint64(maxWorkspaceLength))},
		"instructions": {MaxLength: new(uint64(maxInstructionsLength))},
		"paths":        {MaxItems: new(uint64(maxPaths))},
	}}
}

type Trigger struct{ draft Draft }

func newTrigger(draft Draft) (Trigger, error) {
	if _, err := identity.ParseOptionalProject(draft.ProjectID); err != nil {
		return Trigger{}, ErrInvalid.Wrap(err)
	}
	bounded := boundedText(draft.Title, maxTitleLength) && boundedText(draft.Instructions, maxInstructionsLength) &&
		boundedText(draft.WorkspaceID, identity.MaximumResourceCharacters) && boundedText(draft.Workspace, maxWorkspaceLength)
	absolute := filepath.IsAbs(draft.Workspace) && filepath.Clean(draft.Workspace) == draft.Workspace
	if !bounded || !absolute || len(draft.Paths) == 0 || len(draft.Paths) > maxPaths {
		return Trigger{}, ErrInvalid
	}
	if draft.TargetSessionID != "" {
		if _, err := identity.ParseSession(draft.TargetSessionID); err != nil {
			return Trigger{}, ErrInvalid.Wrap(err)
		}
		if draft.Provider != "" || draft.Model != "" || draft.ReasoningEffort != "" {
			return Trigger{}, ErrInvalid
		}
	} else {
		selection, err := flamemodel.NewWithReasoningEffort(draft.Provider, draft.Model, draft.ReasoningEffort)
		if err != nil || selection.ValidateExact() != nil {
			return Trigger{}, ErrInvalid.Wrap(err)
		}
	}
	seen := make(map[string]bool, len(draft.Paths))
	for _, path := range draft.Paths {
		if !boundedText(path, maxPathLength) || !filepath.IsLocal(path) || filepath.ToSlash(filepath.Clean(path)) != path || seen[path] {
			return Trigger{}, ErrInvalid
		}
		seen[path] = true
	}

	draft.Paths = slices.Clone(draft.Paths)
	return Trigger{draft: draft}, nil
}

func boundedText(value string, maximum int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= maximum && strings.TrimSpace(value) != "" && !strings.ContainsRune(value, 0)
}

func (t Trigger) Draft() Draft {
	draft := t.draft
	draft.Paths = slices.Clone(draft.Paths)
	return draft
}

// Affected returns the watched paths that the changed files belong to.
func (t Trigger) Affected(changed []string) []string {
	return slices.DeleteFunc(slices.Clone(t.draft.Paths), func(path string) bool {
		return !slices.ContainsFunc(changed, func(name string) bool {
			return name == path || path == "." || strings.HasPrefix(name, path+"/")
		})
	})
}

type Snapshot struct {
	Revision int64  `json:"revision" jsonschema:"minimum=1"`
	Trigger  *Draft `json:"trigger,omitzero"`
}

type Configuration struct {
	revision int64
	trigger  *Trigger
}

func Initial() Configuration { return Configuration{revision: 1} }

func Restore(snapshot Snapshot) (Configuration, error) {
	if snapshot.Revision < 1 || snapshot.Revision > exactint.Maximum {
		return Configuration{}, ErrInvalid
	}
	value := Configuration{revision: snapshot.Revision}
	if snapshot.Trigger != nil {
		trigger, err := newTrigger(*snapshot.Trigger)
		if err != nil {
			return Configuration{}, err
		}
		value.trigger = &trigger
	}
	return value, nil
}

func (c Configuration) Snapshot() Snapshot {
	value := Snapshot{Revision: c.revision}
	if c.trigger != nil {
		draft := c.trigger.Draft()
		value.Trigger = &draft
	}
	return value
}

func (c Configuration) Replace(expected int64, draft *Draft) (Configuration, error) {
	if c.revision < 1 || c.revision == exactint.Maximum {
		return Configuration{}, ErrInvalid
	}
	if expected != c.revision {
		return Configuration{}, ErrRevision
	}
	return Restore(Snapshot{Revision: c.revision + 1, Trigger: draft})
}

func (c Configuration) Trigger() (Trigger, bool) {
	if c.trigger == nil {
		return Trigger{}, false
	}
	return *c.trigger, true
}

func (c Configuration) Revision() int64 { return c.revision }
