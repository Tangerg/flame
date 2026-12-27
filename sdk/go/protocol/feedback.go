package protocol

import (
	"encoding/json/jsontext"
	"time"
)

type Span struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
	EndLine     int `json:"endLine"`
	EndColumn   int `json:"endColumn"`
}

//flame:enum
type ReviewSide string

const (
	SideBefore ReviewSide = "before"
	SideAfter  ReviewSide = "after"
)

type ReviewLocation struct {
	Comparison Comparison `json:"comparison"`
	ChangeID   string     `json:"changeId"`
	Side       ReviewSide `json:"side"`
	Path       string     `json:"path"`
	FirstLine  int        `json:"firstLine"`
	LastLine   int        `json:"lastLine"`
}

type Observation struct {
	Target       Ref             `json:"target"`
	Digest       string          `json:"digest"`
	Source       Source          `json:"source"`
	Payload      jsontext.Value  `json:"payload"`
	Block        *int            `json:"block,omitzero"`
	Span         *Span           `json:"span,omitzero"`
	Location     *ReviewLocation `json:"location,omitzero"`
	SupersedesID string          `json:"supersedesId,omitempty"`
}
type FeedbackRequest struct {
	SessionKey
	Observation
	// IfAbsent guards a first save at this position and cannot be combined with SupersedesID.
	IfAbsent bool `json:"ifAbsent,omitzero"`
}

type Annotation struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Author    Actor  `json:"author"`
	Observation
	CreatedAt time.Time `json:"createdAt"`
}
