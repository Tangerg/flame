package diff

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

type Status string

const (
	StatusConflict  Status = "conflict"
	StatusAdded     Status = "added"
	StatusModified  Status = "modified"
	StatusDeleted   Status = "deleted"
	StatusRenamed   Status = "renamed"
	StatusUntracked Status = "untracked"
)

type Change struct {
	BeforeDigest, AfterDigest string
	Staged, Unstaged          bool
	Path                      string
	Status                    Status
	PreviousPath              string
	Binary                    bool
	NonUTF8Patch              bool
	// Repository marks a folder with a repository of its own, whose files this
	// comparison does not look into.
	Repository bool
	Added      int
	Removed    int
}

type PatchFile struct {
	Change
	// Git writes a type change as a deletion and an addition for one path.
	Fragments []string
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
	NoNewline bool
}

type File struct {
	Patch                 string
	LeftLines, RightLines int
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
	return errors.New("diff: invalid baseline")
}

type Mode string

const (
	Worktree Mode = "all"
	Staged   Mode = "staged"
	Unstaged Mode = "unstaged"
	Base     Mode = "base"
)

type Budget struct {
	Files int
	Rows  int
	Bytes int
}

type Revision struct {
	Baseline                Baseline
	IndexDigest, TreeDigest string
}

type WorktreeStatus struct {
	Revision
	Dirty bool
}

type Result struct {
	Revision
	Files []File
}
