package runs

import (
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"errors"
	"github.com/Tangerg/flame/sdk/go/identity"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

var ErrEditForbidden = errors.New("runs: approval edit outside the proposed arguments")

// An edit can replace an advertised scalar. It cannot smuggle new members or
// change array shape, the selected tools of a script, or a reviewed file target.
func (a ApprovalPrompt) EditablePaths(initial tool.Arguments) []string {
	paths := []string{}
	for path, node := range argumentNodes(initial) {
		if node.editable(a.Tool, path) {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return paths
}

type argumentNode struct {
	kind  byte
	value any
}

func (n argumentNode) editable(ref tool.Ref, path string) bool {
	if n.kind != 'v' {
		return false
	}
	switch ref.MatchField() {
	case tool.MatchPath:
		return path != "/path"
	case tool.MatchTools:
		return path != "/tools" && !strings.HasPrefix(path, "/tools/")
	default:
		return true
	}
}

func argumentNodes(args tool.Arguments) map[string]argumentNode {
	nodes := map[string]argumentNode{}
	var visit func(jsontext.Pointer, any)
	visit = func(path jsontext.Pointer, value any) {
		switch current := value.(type) {
		case map[string]any:
			nodes[string(path)] = argumentNode{kind: '{'}
			for name, child := range current {
				visit(path.AppendToken(name), child)
			}
		case []any:
			nodes[string(path)] = argumentNode{kind: '['}
			for index, child := range current {
				visit(path.AppendToken(strconv.Itoa(index)), child)
			}
		default:
			nodes[string(path)] = argumentNode{kind: 'v', value: value}
		}
	}
	visit("", args.Map())
	return nodes
}

func (a ApprovalPrompt) validateEdits(changed tool.Arguments) error {
	initial, err := tool.ParseArguments(a.Arguments)
	if err != nil {
		return err
	}
	before, after := argumentNodes(initial), argumentNodes(changed)
	if len(before) != len(after) {
		return ErrEditForbidden
	}
	for path, node := range before {
		next, ok := after[path]
		if !ok || node.kind != next.kind || (node.value != next.value && !node.editable(a.Tool, path)) {
			return ErrEditForbidden
		}
	}
	return nil
}

func (a ApprovalPrompt) Risk(arguments tool.Arguments) approval.PromptCause {
	if a.Tool.MatchField() == tool.MatchCommand {
		command, _ := arguments.StringField("command")
		return (approval.ToolCallInput{Mode: approval.ModeSafe, Tool: a.Tool, RequireApproval: true, SafetyClass: a.SafetyClass, FileMutation: tool.FileMutationNone, ShellCommand: command}).Plan().PromptCause()
	}
	return a.Cause
}

var (
	ErrPreviewChanged = errors.New("runs: approval preview is no longer valid")
	ErrPreviewExpired = errors.New("runs: approval preview expired")
)

type ApprovalPreview struct {
	ID              string            `json:"-"`
	RootRunID       identity.RunID    `json:"-"`
	ItemID          identity.ItemID   `json:"-"`
	ExpiresAt       time.Time         `json:"-"`
	SetVersion      string            `json:"setVersion"`
	RulesVersion    string            `json:"rulesVersion,omitempty"`
	ProposalDigest  string            `json:"proposalDigest"`
	Decision        approval.Decision `json:"decision"`
	Scope           approval.Scope    `json:"scope,omitempty"`
	EditedArguments string            `json:"editedArguments,omitempty"`
	HasConflicts    bool              `json:"hasConflicts,omitzero"`
}

func (c *Coordinator) StagePreview(ctx context.Context, value ApprovalPreview) (ApprovalPreview, error) {
	now := time.Now().UTC()
	value.ID = "prv_" + rand.Text()
	value.ExpiresAt = now.Add(10 * time.Minute)
	if err := c.interrupts.SavePreview(ctx, value, now); err != nil {
		return ApprovalPreview{}, err
	}
	return value, nil
}

func (c *Coordinator) ApprovalPreview(ctx context.Context, id string) (ApprovalPreview, error) {
	value, found, err := c.interrupts.Preview(ctx, id)
	if err != nil {
		return ApprovalPreview{}, err
	}
	if !found {
		return ApprovalPreview{}, ErrPreviewChanged
	}
	if !value.ExpiresAt.After(time.Now()) {
		return ApprovalPreview{}, ErrPreviewExpired
	}
	return value, nil
}
