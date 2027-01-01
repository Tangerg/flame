package sessions

// ContextKind tells apart what a request gives to its model.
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
	Kind   ContextKind
	Tokens int64
}

// ContextEstimate is what the next message of a Session sends to its model.
// A limit is zero while nothing is published about that model.
type ContextEstimate struct {
	Window     int64
	CompactsAt int64
	Parts      []ContextPart
}
