package transcriptjson

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/question"
)

type Approval struct {
	Decision      approval.Decision `json:"decision"`
	Edit          *tool.Arguments   `json:"editedArguments,omitzero"`
	Reason        string            `json:"reason,omitempty"`
	RememberScope approval.Scope    `json:"rememberScope,omitempty"`
}

func CaptureApproval(r approval.Resolution) Approval {
	return Approval{
		Decision: r.Decision(), Edit: r.EditedArguments(),
		Reason: r.Reason(), RememberScope: r.RememberScope(),
	}
}

func (a Approval) Resolution() (approval.Resolution, error) {
	return approval.Resolve(a.Decision, a.RememberScope, a.Edit, a.Reason)
}

type QuestionFields []field

type field struct {
	Prompt      string        `json:"prompt"`
	Header      string        `json:"header,omitempty"`
	Kind        question.Kind `json:"kind"`
	Options     []option      `json:"options,omitempty"`
	Multiple    bool          `json:"multiple,omitzero"`
	AllowCustom bool          `json:"allowCustom,omitzero"`
}

type option struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Preview     string `json:"preview,omitempty"`
}

func CaptureFields(fields []transcript.QuestionField) QuestionFields {
	result := make(QuestionFields, len(fields))
	for i, f := range fields {
		result[i] = field{Prompt: f.Prompt, Header: f.Header, Kind: f.Kind, Multiple: f.Multiple, AllowCustom: f.AllowCustom}
		for _, o := range f.Options {
			result[i].Options = append(result[i].Options, option(o))
		}
	}
	return result
}

func (q QuestionFields) Decode() []transcript.QuestionField {
	fields := make([]transcript.QuestionField, len(q))
	for i, f := range q {
		fields[i] = transcript.QuestionField{Prompt: f.Prompt, Header: f.Header, Kind: f.Kind, Multiple: f.Multiple, AllowCustom: f.AllowCustom}
		for _, o := range f.Options {
			fields[i].Options = append(fields[i].Options, transcript.QuestionOption(o))
		}
	}
	return fields
}
