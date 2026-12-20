package git

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
)

const (
	rawChangeFields = 5
	numstatFields   = 3
)

func changeSummaryFlags() []string { return []string{"--raw", "--numstat", "-z"} }

type comparisonFile struct {
	diff.Change
	typeChanged bool
	left, right string
}

type comparisonSummary struct {
	files     []comparisonFile
	patch     []byte
	truncated bool
}

type changeSummaryReader struct{ unread []byte }

func (r *changeSummaryReader) field() string {
	field, rest, _ := bytes.Cut(r.unread, []byte{0})
	r.unread = rest
	return string(field)
}

func (output worktreeComparisonOutput) summarize(maxChanges int) (comparisonSummary, error) {
	// Git uses a blank NUL-delimited record to separate metadata from the patch.
	metadata, patch, _ := bytes.Cut(output.data, []byte{0, 0})
	summary := comparisonSummary{patch: patch}
	reader := changeSummaryReader{unread: metadata}
	for len(reader.unread) != 0 && reader.unread[0] == ':' {
		file, err := reader.change()
		if err != nil {
			return comparisonSummary{}, err
		}
		if len(summary.files) >= maxChanges {
			summary.truncated = true
			continue
		}
		file.Status = output.status(file.Path, file.Status)
		summary.files = append(summary.files, file)
	}
	// Raw and numstat records have the same order because Git emits both from one diff queue.
	for index := range summary.files {
		if err := reader.lineCounts(&summary.files[index].Change); err != nil {
			return comparisonSummary{}, err
		}
	}
	if !summary.truncated && len(reader.unread) != 0 {
		return comparisonSummary{}, fmt.Errorf("git: numstat contains additional file records")
	}
	return summary, nil
}

func (r *changeSummaryReader) change() (comparisonFile, error) {
	header := strings.Fields(r.field())
	if len(header) != rawChangeFields {
		return comparisonFile{}, fmt.Errorf("git: malformed raw change header %q", header)
	}
	file := comparisonFile{Change: diff.Change{Path: r.field()}, left: header[2], right: header[3]}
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
		file.typeChanged = true
	case 'R':
		file.Status = diff.StatusRenamed
		file.PreviousPath, file.Path = file.Path, r.field()
	default:
		return comparisonFile{}, fmt.Errorf("git: unsupported raw change status %q", status)
	}
	if file.Path == "" || file.Status == diff.StatusRenamed && file.PreviousPath == "" {
		return comparisonFile{}, fmt.Errorf("git: raw change has a missing path")
	}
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
