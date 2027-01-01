package protocol

// ContextKind tells apart what a request gives to its model. Instructions are
// those of Flame, the project and standing plugin text. State is the goal, the
// plan and running commands. References are what plugins and hooks added to a
// message.
//
//flame:enum
type ContextKind string

const (
	ContextInstructions ContextKind = "instructions"
	ContextTools        ContextKind = "tools"
	ContextState        ContextKind = "state"
	ContextSummary      ContextKind = "summary"
	ContextReferences   ContextKind = "references"
	ContextMessages     ContextKind = "messages"
	ContextReplies      ContextKind = "replies"
	ContextToolResults  ContextKind = "toolResults"
)

type ContextPart struct {
	Kind   ContextKind `json:"kind"`
	Tokens string      `json:"tokens"`
}

// SessionContext estimates what the next message of a Session sends to its
// model. Only the latest answered root request in this history supplies
// context beyond the conversation and a count to calibrate the estimate.
type SessionContext struct {
	SessionKey
	Model SessionModel  `json:"model"`
	Parts []ContextPart `json:"parts"`
	// Window is the published context window of the model.
	Window string `json:"window,omitempty"`
	// CompactsAt is the size at which Runtime compacts on its own.
	CompactsAt string `json:"compactsAt,omitempty"`
}
