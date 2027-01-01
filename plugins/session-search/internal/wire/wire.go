package wire

import "time"

const Find = "flame.session-search/find.v1"

type FindInput struct {
	// Query is empty for the newest message of each Session.
	Query string `json:"query,omitzero" jsonschema:"maxLength=1024"`
}

// Match is the newest message of a Session that contains every word.
type Match struct {
	SessionID string    `json:"sessionId"`
	Title     string    `json:"title"`
	ItemID    string    `json:"itemId"`
	SentAt    time.Time `json:"sentAt"`
	Excerpt   string    `json:"excerpt"`
	// Found says where the words are in the excerpt.
	Found []Span `json:"found"`
}

// Span is a part of a text in UTF-16 units.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type FindResult struct {
	Matches []Match `json:"matches"`
	// Incomplete says that some Sessions could not be searched yet.
	Incomplete bool `json:"incomplete,omitzero"`
}
