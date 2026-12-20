package protocol

import (
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
)

//flame:enum
type ItemOrder string

const (
	ItemOrderAsc  ItemOrder = "asc"
	ItemOrderDesc ItemOrder = "desc"
)

type ItemReadWindow struct {
	ItemBytes *int `json:"itemBytes,omitzero"`
}

//flame:enum
type MessagePhase string

const (
	MessagePhaseCommentary  MessagePhase = "commentary"
	MessagePhaseFinalAnswer MessagePhase = "final"
)

//flame:enum
type SafetyClass string

const (
	SafetyClassSafe    SafetyClass = "safe"
	SafetyClassWrite   SafetyClass = "write"
	SafetyClassExec    SafetyClass = "exec"
	SafetyClassNetwork SafetyClass = "network"
)

type QuestionFieldType string

const (
	QuestionFieldText   QuestionFieldType = QuestionFieldType(questioncontract.Text)
	QuestionFieldChoice QuestionFieldType = QuestionFieldType(questioncontract.Choice)
)

func (QuestionFieldType) Values() []string { return questioncontract.Kind("").Values() }

type GetItemRequest struct {
	SessionKey
	ItemID string `json:"itemId"`
}

type QuestionField struct {
	Prompt      string            `json:"prompt"`
	Header      string            `json:"header,omitempty"`
	Type        QuestionFieldType `json:"type"`
	Options     []QuestionOption  `json:"options,omitempty"`
	Multiple    bool              `json:"multiple,omitzero"`
	AllowCustom bool              `json:"allowCustom,omitzero"`
}

type QuestionOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Preview     string `json:"preview,omitempty"`
}
