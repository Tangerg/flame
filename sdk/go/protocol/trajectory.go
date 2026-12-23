package protocol

import "time"

type ListTrajectoryRequest struct {
	SessionKey
	PageQuery
	RunID           string `json:"runId,omitempty"`
	IncludeChildren bool   `json:"includeChildren,omitzero"`
	ItemID          string `json:"itemId,omitempty"`
	Kind            string `json:"kind,omitempty"`
}
type Trace struct {
	ID             string       `json:"id"`
	SessionID      string       `json:"sessionId"`
	RunID          string       `json:"runId,omitempty"`
	ItemID         string       `json:"itemId,omitempty"`
	CallID         string       `json:"callId,omitempty"`
	AttemptID      string       `json:"attemptId,omitempty"`
	OccurredAt     time.Time    `json:"occurredAt"`
	Kind           string       `json:"kind"`
	Summary        string       `json:"summary"`
	Evidence       []Ref        `json:"evidence"`
	Effects        []Effect     `json:"effects"`
	EvidenceDigest string       `json:"evidenceDigest,omitempty"`
	Annotations    []Annotation `json:"annotations"`
}
type ArchiveBlob struct {
	SHA256    string `json:"sha256"`
	Bytes     string `json:"bytes"`
	MediaType string `json:"mediaType"`
	Data      []byte `json:"data"`
}

const TrajectoryRevision = "flame.trajectory.3"

type Trajectory struct {
	Format   string `json:"format"`
	Revision string `json:"revision"`
	SessionKey
	ObservedAt time.Time     `json:"observedAt"`
	Entries    []Trace       `json:"entries"`
	Runs       []Run         `json:"runs"`
	Items      []Item        `json:"items"`
	Calls      []Invocation  `json:"calls"`
	Attempts   []Attempt     `json:"attempts"`
	Blobs      []ArchiveBlob `json:"blobs"`
}
