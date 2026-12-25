package protocol

type ListChangesRequest struct {
	WorkspaceID string         `json:"workspaceId"`
	Mode        ComparisonMode `json:"mode"`
	Revision    string         `json:"revision,omitempty"`
	PageQuery
}

type Changes struct {
	Page[FileChange]
	Comparison Comparison `json:"comparison"`
}

//flame:enum
type ChangeKind string

const (
	ChangeAdded     ChangeKind = "added"
	ChangeModified  ChangeKind = "modified"
	ChangeDeleted   ChangeKind = "deleted"
	ChangeRenamed   ChangeKind = "renamed"
	ChangeUntracked ChangeKind = "untracked"
	ChangeConflict  ChangeKind = "conflict"
)

type FileChange struct {
	ID           string     `json:"id"`
	Path         string     `json:"path"`
	OldPath      string     `json:"oldPath,omitempty"`
	Kind         ChangeKind `json:"kind"`
	Staged       bool       `json:"staged"`
	Unstaged     bool       `json:"unstaged"`
	Binary       bool       `json:"binary"`
	NonUTF8      bool       `json:"nonUtf8"`
	BeforeDigest string     `json:"beforeDigest,omitempty"`
	AfterDigest  string     `json:"afterDigest,omitempty"`
	AddedLines   *int       `json:"addedLines,omitzero"`
	DeletedLines *int       `json:"deletedLines,omitzero"`
}

//flame:enum
type DiffFormat string

const (
	DiffFormatUnified DiffFormat = "unified"
	DiffFormatRows    DiffFormat = "rows"
	DiffFormatSummary DiffFormat = "summary"
)

//flame:enum
type DiffReason string

const (
	DiffReasonBinary   DiffReason = "binary"
	DiffReasonConflict DiffReason = "conflict"
	DiffReasonEmpty    DiffReason = "empty"
	DiffReasonSummary  DiffReason = "summary"
	DiffReasonNonUTF8  DiffReason = "nonUtf8"
	// DiffReasonRepository stands for a folder with a repository of its own.
	DiffReasonRepository DiffReason = "repository"
)

//flame:enum
type DiffRowKind string

const (
	DiffRowHunk    DiffRowKind = "hunk"
	DiffRowContext DiffRowKind = "context"
	DiffRowAdded   DiffRowKind = "added"
	DiffRowDeleted DiffRowKind = "deleted"
)

// GetDiffRequest reads a comparison as it is now. A Revision refuses any other.
type GetDiffRequest struct {
	WorkspaceID string         `json:"workspaceId"`
	Mode        ComparisonMode `json:"mode"`
	Revision    string         `json:"revision,omitempty"`
	ChangeIDs   []string       `json:"changeIds,omitzero"`
	Format      DiffFormat     `json:"format"`
}
type DiffRow struct {
	Kind      DiffRowKind `json:"kind"`
	LeftLine  int         `json:"leftLine,omitzero"`
	RightLine int         `json:"rightLine,omitzero"`
	Text      string      `json:"text"`
	NoNewline bool        `json:"noNewline"`
}
type DiffFile struct {
	Change FileChange `json:"change"`
	Text   string     `json:"text,omitempty"`
	Rows   []DiffRow  `json:"rows,omitzero"`
	Reason DiffReason `json:"reason,omitempty"`
}
type Diff struct {
	Comparison Comparison `json:"comparison"`
	Format     DiffFormat `json:"format"`
	Files      []DiffFile `json:"files,omitzero"`
	Manifest   *Content   `json:"manifest,omitzero"`
}
