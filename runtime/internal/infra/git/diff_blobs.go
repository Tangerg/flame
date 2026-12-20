package git

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
)

type sideEvidence struct {
	digest string
	lines  int
}

// Blob ids belong to Git's object format. Public digests identify raw bytes
// regardless of the repository hash algorithm.
func (v treeComparison) attachDigests(files []diff.File, summary []comparisonFile) error {
	var input strings.Builder
	sides := map[string]sideEvidence{}
	for _, value := range summary {
		for _, id := range []string{value.left, value.right} {
			if strings.Trim(id, "0") == "" {
				continue
			}
			if _, found := sides[id]; found {
				continue
			}
			input.WriteString(id + "\n")
			sides[id] = sideEvidence{}
		}
	}
	if input.Len() == 0 {
		return nil
	}
	sizes, err := privateRead(v.query, strings.NewReader(input.String()), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return err
	}
	remaining := v.budget.Bytes
	for line := range strings.Lines(string(sizes)) {
		n, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil || n < 0 {
			return errors.New("git: missing comparison blob")
		}
		if n > remaining {
			return ErrResultTooLarge
		}
		remaining -= n
	}
	data, err := privateRead(v.query, strings.NewReader(input.String()), "cat-file", "--batch")
	if err != nil {
		return err
	}
	for len(data) > 0 {
		head, body, ok := bytes.Cut(data, []byte{'\n'})
		fields := strings.Fields(string(head))
		if !ok || len(fields) != 3 || fields[1] != "blob" {
			return errors.New("git: invalid comparison blob header")
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil || n < 0 || n >= len(body) || body[n] != '\n' {
			return errors.New("git: incomplete comparison blob")
		}
		lines := bytes.Count(body[:n], []byte{'\n'})
		if n > 0 && body[n-1] != '\n' {
			lines++
		}
		sides[fields[0]] = sideEvidence{digest: fmt.Sprintf("%x", sha256.Sum256(body[:n])), lines: lines}
		data = body[n+1:]
	}
	for i, entry := range summary {
		left, right := sides[entry.left], sides[entry.right]
		files[i].BeforeDigest, files[i].LeftLines = left.digest, left.lines
		files[i].AfterDigest, files[i].RightLines = right.digest, right.lines
	}
	return nil
}
