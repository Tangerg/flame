package diff

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

type Status string

const (
	StatusAdded     Status = "added"
	StatusModified  Status = "modified"
	StatusDeleted   Status = "deleted"
	StatusRenamed   Status = "renamed"
	StatusUntracked Status = "untracked"
)

type Change struct {
	Path         string
	Status       Status
	PreviousPath string
	Binary       bool
	NonUTF8Patch bool
	Added        int
	Removed      int
}

type RowType string

const (
	RowHunk    RowType = "hunk"
	RowContext RowType = "context"
	RowAdded   RowType = "added"
	RowDeleted RowType = "deleted"
)

type Row struct {
	Type      RowType
	Text      string
	LeftLine  int
	RightLine int
	Code      string
	NoNewline bool
}

type File struct {
	Change
	Rows []Row
}

type BaselineType string

const (
	BaselineHead      BaselineType = "head"
	BaselineMergeBase BaselineType = "mergeBase"
	BaselineEmptyTree BaselineType = "emptyTree"
)

type Baseline struct {
	Type   BaselineType
	Commit string
}

func (b Baseline) Validate() error {
	switch b.Type {
	case BaselineEmptyTree:
		if b.Commit == "" {
			return nil
		}
	case BaselineHead, BaselineMergeBase:
		if len(b.Commit) == hex.EncodedLen(sha1.Size) || len(b.Commit) == hex.EncodedLen(sha256.Size) {
			if _, err := hex.DecodeString(b.Commit); err == nil {
				return nil
			}
		}
	}
	return errors.New("workspace: invalid diff baseline")
}

type Mode string

const (
	Worktree Mode = "worktree"
	Base     Mode = "base"
)

type Format string

const (
	Rows   Format = "rows"
	Raw    Format = "raw"
	Visual Format = "visual"
)

type Budget struct {
	Files int
	Rows  int
	Bytes int
}

type Result struct {
	Format    Format
	Baseline  Baseline
	Patch     string
	Files     []File
	Truncated bool
	Budget    Budget
}
