package runs

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"errors"
	"io"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrEditForbidden = errors.New("runs: approval edit outside the proposed arguments")

// EditableFields names the top-level arguments containing a scalar the user
// can replace. An edit preserves object members, array positions, the declared
// tools of a script and the target of a file operation.
func (a ApprovalPrompt) EditableFields() []string {
	fields := a.editFields(a.Arguments)
	names := []string{}
	for _, more := fields.next(); more; _, more = fields.next() {
		if len(names) == 0 || names[len(names)-1] != fields.name {
			names = append(names, fields.name)
		}
	}
	return names
}

func (a ApprovalPrompt) validateEdits(changed tool.Arguments) error {
	before, after := a.editFields(a.Arguments), a.editFields(changed)
	for {
		original, more := before.next()
		if replacement, ok := after.next(); more != ok || original != replacement {
			return ErrEditForbidden
		}
		if !more {
			return nil
		}
	}
}

type editFields struct {
	*jsontext.Decoder
	raw    string
	target tool.MatchField
	name   string
}

func (a ApprovalPrompt) editFields(args tool.Arguments) *editFields {
	raw := args.Canonical()
	return &editFields{Decoder: jsontext.NewDecoder(bytes.NewBufferString(raw)), raw: raw, target: a.Tool.Ref.MatchField()}
}

// Canonical arguments are valid JSON with ordered keys. Compare the text
// between successive editable scalars, including all protected values.
func (f *editFields) next() (fixed string, more bool) {
	start := f.InputOffset()
	for {
		end := f.InputOffset()
		token, err := f.ReadToken()
		if err == io.EOF {
			return f.raw[start:], false
		}
		if err != nil {
			panic(err)
		}
		switch token.Kind() {
		case '{', '}', '[', ']':
			continue
		}
		// Each object member occupies two positions, name first.
		depth := f.StackDepth()
		parent, index := f.StackIndex(depth)
		if parent != '{' || index%2 == 0 {
			return f.raw[start:end], true
		}
		if depth == 1 {
			f.name = token.String()
			if (f.target == tool.MatchPath || f.target == tool.MatchTools) && f.name == string(f.target) {
				if err := f.SkipValue(); err != nil {
					panic(err)
				}
			}
		}
	}
}

func (a ApprovalPrompt) Risk(target tool.ApprovalTarget) approval.PromptCause {
	if a.Tool.Ref.MatchField() != tool.MatchCommand {
		return a.Cause
	}
	input := approval.ToolCallInput{Tool: a.Tool, Subject: target.Subject(), RequireApproval: true, FileMutation: tool.FileMutationNone}
	return input.Plan(approval.ModeSafe).PromptCause()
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
	ProposalDigest  string            `json:"proposalDigest"`
	Decision        approval.Decision `json:"decision"`
	Scope           approval.Scope    `json:"scope,omitempty"`
	EditedArguments *tool.Arguments   `json:"editedArguments,omitzero"`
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
