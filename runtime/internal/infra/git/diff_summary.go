package git

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
)

const (
	diffFileHeader  = "diff --git "
	rawChangeFields = 5
	numstatFields   = 3
)

func changeSummaryFlags() []string { return []string{"--raw", "--numstat", "-z"} }

type comparisonFile struct {
	diff.PatchFile
	left, right string
}

// Patch owns one Git output. Bytes is the exact patch Git can apply.
// Treat the bytes as read-only for the lifetime of the review.
type Patch struct {
	Bytes     []byte
	metadata  []byte
	untracked map[string]struct{}
}

func splitComparison(data []byte, untracked map[string]struct{}) Patch {
	// A blank NUL-delimited record separates the raw and numstat records from the patch.
	metadata, patch, _ := bytes.Cut(data, []byte{0, 0})
	return Patch{metadata: metadata, Bytes: patch, untracked: untracked}
}

type changeSummaryReader struct{ unread []byte }

func (r *changeSummaryReader) field() string {
	field, rest, _ := bytes.Cut(r.unread, []byte{0})
	r.unread = rest
	return string(field)
}

func (p Patch) comparisonFiles(maxFiles int) ([]comparisonFile, error) {
	reader := changeSummaryReader{unread: p.metadata}
	var files []comparisonFile
	for len(reader.unread) != 0 && reader.unread[0] == ':' {
		if len(files) >= maxFiles {
			return nil, ErrResultTooLarge
		}
		file, err := reader.change()
		if err != nil {
			return nil, err
		}
		if _, untracked := p.untracked[file.Path]; untracked && file.Status == diff.StatusAdded {
			file.Status = diff.StatusUntracked
		}
		files = append(files, file)
	}
	// One Git diff queue orders all three streams. Paths come only from the raw records.
	patch := string(p.Bytes)
	for i := range files {
		file := &files[i]
		if err := reader.lineCounts(&file.Change); err != nil {
			return nil, err
		}
		for j := range file.Fragments {
			if !strings.HasPrefix(patch, diffFileHeader) {
				return nil, fmt.Errorf("git: patch omitted a fragment for %q", file.Path)
			}
			end := len(patch)
			if next := strings.Index(patch, "\n"+diffFileHeader); next >= 0 {
				end = next + 1
			}
			file.Fragments[j], patch = patch[:end], patch[end:]
		}
	}
	if len(reader.unread) != 0 || patch != "" {
		return nil, errors.New("git: numstat or patch contains an unreported file")
	}
	return files, nil
}

func (r *changeSummaryReader) change() (comparisonFile, error) {
	header := strings.Fields(r.field())
	if len(header) != rawChangeFields {
		return comparisonFile{}, fmt.Errorf("git: malformed raw change header %q", header)
	}
	file := comparisonFile{left: header[2], right: header[3]}
	file.Path = r.field()
	fragments := 1
	if header[0] == ":160000" {
		file.left = ""
	}
	if header[1] == "160000" {
		file.right = ""
	}
	status := header[rawChangeFields-1]
	switch status[0] {
	case 'A':
		file.Status = diff.StatusAdded
	case 'D':
		file.Status = diff.StatusDeleted
	case 'M', 'U':
		file.Status = diff.StatusModified
	case 'T':
		file.Status = diff.StatusModified
		fragments++
	case 'R':
		file.Status = diff.StatusRenamed
		file.PreviousPath, file.Path = file.Path, r.field()
	default:
		return comparisonFile{}, fmt.Errorf("git: unsupported raw change status %q", status)
	}
	if file.Path == "" || file.Status == diff.StatusRenamed && file.PreviousPath == "" {
		return comparisonFile{}, errors.New("git: raw change has a missing path")
	}
	file.Fragments = make([]string, fragments)
	return file, nil
}

func (r *changeSummaryReader) lineCounts(file *diff.Change) error {
	record := r.field()
	parts := strings.SplitN(record, "\t", numstatFields)
	if len(parts) != numstatFields {
		return fmt.Errorf("git: malformed numstat record %q for %q", record, file.Path)
	}
	path := parts[2]
	if file.Status == diff.StatusRenamed && path == "" {
		previous := r.field()
		path = r.field()
		if previous != file.PreviousPath {
			return fmt.Errorf("git: numstat rename source %q differs from %q", previous, file.PreviousPath)
		}
	}
	if path != file.Path {
		return fmt.Errorf("git: numstat path %q differs from %q", path, file.Path)
	}
	if parts[0] == "-" && parts[1] == "-" {
		file.Binary = true
		return nil
	}
	added, addErr := strconv.Atoi(parts[0])
	removed, removeErr := strconv.Atoi(parts[1])
	if addErr != nil || removeErr != nil || added < 0 || removed < 0 {
		return fmt.Errorf("git: invalid numstat counts in %q", record)
	}
	file.Added, file.Removed = added, removed
	return nil
}
