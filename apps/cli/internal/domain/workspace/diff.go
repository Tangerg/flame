package workspace

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Change struct {
	Path         string
	Status       protocol.ChangeKind
	PreviousPath string
	Added        *int
	Removed      *int
	Binary       bool
}

type DiffRequest struct {
	Workspace string
	Path      string
	Mode      protocol.ComparisonMode
	Format    protocol.DiffFormat
	RowLimit  DiffRowLimit
}

type DiffRowLimit struct{ rows int }

func DefaultDiffRowLimit() DiffRowLimit { return DiffRowLimit{} }

func NewDiffRowLimit(rows int) (DiffRowLimit, error) {
	if rows <= 0 {
		return DiffRowLimit{}, errors.New("workspace diff row limit must be positive")
	}
	return DiffRowLimit{rows: rows}, nil
}

func (l DiffRowLimit) Rows() int { return l.rows }

func (d DiffRequest) Validate() error {
	if strings.TrimSpace(d.Workspace) == "" {
		return errors.New("workspace diff workspace is empty")
	}
	if d.Format != "" && d.Format != protocol.DiffFormatRows && d.Format != protocol.DiffFormatUnified {
		return fmt.Errorf("workspace diff: unsupported terminal format %q", d.Format)
	}
	switch d.Mode {
	case "", protocol.CompareAll, protocol.CompareBase, protocol.CompareStaged, protocol.CompareUnstaged:
	default:
		return fmt.Errorf("workspace diff: unsupported mode %q", d.Mode)
	}
	return nil
}

type FileDiff struct {
	Change
	Rows []protocol.DiffRow
	// Reason says why there are no rows.
	Reason protocol.DiffReason
}

type Diff struct {
	Comparison protocol.Comparison
	Files      []FileDiff
	Patch      string
	Truncated  bool
}

func (d Diff) Validate() error {
	if err := protocol.ValidateWireTree(d.Comparison); err != nil {
		return fmt.Errorf("workspace diff baseline: %w", err)
	}
	if d.Patch != "" && len(d.Files) != 0 {
		return errors.New("workspace diff mixes raw and structured representations")
	}
	paths := make(map[string]struct{}, len(d.Files))
	for index, file := range d.Files {
		if _, duplicate := paths[file.Path]; duplicate {
			return fmt.Errorf("file diff %d repeats path %q", index, file.Path)
		}
		paths[file.Path] = struct{}{}
		if file.Reason != "" && len(file.Rows) != 0 {
			return fmt.Errorf("file diff %d has rows although its reason is %q", index, file.Reason)
		}
	}
	return nil
}
