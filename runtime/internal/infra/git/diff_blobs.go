package git

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

type sideEvidence struct {
	digest string
	lines  int
}

// Blob ids belong to Git's object format. Public digests identify raw bytes
// regardless of the repository hash algorithm.
func (c treeComparison) attachDigests(files []diff.File, summary []comparisonFile, remaining int) error {
	var ids []string
	sides := map[string]sideEvidence{}
	for _, value := range summary {
		for _, id := range []string{value.left, value.right} {
			if strings.Trim(id, "0") == "" {
				continue
			}
			if _, found := sides[id]; found {
				continue
			}
			ids = append(ids, id)
			sides[id] = sideEvidence{}
		}
	}
	const blockSize = 8 << 10
	buffer := make([]byte, blockSize)
	hash := sha256.New()
	err := readBlobs(c.query, ids, func(id string, content *io.LimitedReader) error {
		if content.N > int64(remaining) {
			return ErrResultTooLarge
		}
		remaining -= int(content.N)
		hash.Reset()
		lines := 0
		for content.N > 0 {
			chunk := buffer[:min(content.N, blockSize)]
			if _, err := io.ReadFull(content, chunk); err != nil {
				return err
			}
			hash.Write(chunk)
			lines += bytes.Count(chunk, []byte{'\n'})
			if content.N == 0 && chunk[len(chunk)-1] != '\n' {
				lines++
			}
		}
		sides[id] = sideEvidence{digest: hex.EncodeToString(hash.Sum(nil)), lines: lines}
		return nil
	})
	if err != nil {
		return err
	}
	for i, entry := range summary {
		left, right := sides[entry.left], sides[entry.right]
		files[i].BeforeDigest, files[i].LeftLines = left.digest, left.lines
		files[i].AfterDigest, files[i].RightLines = right.digest, right.lines
	}
	return nil
}

// Git answers --batch in input order. A blob can contain any bytes, including
// the newline that separates it from the next header.
func readBlobs(query process.WorktreeQuery, ids []string, read func(string, *io.LimitedReader) error) error {
	if len(ids) == 0 {
		return nil
	}
	args := []string{"cat-file", "--batch"}
	input := strings.NewReader(strings.Join(ids, "\n") + "\n")
	result, err := query.Stream(input, func(stdout io.Reader) error {
		reader := bufio.NewReader(stdout)
		for _, id := range ids {
			header, err := reader.ReadString('\n')
			if err != nil {
				return err
			}
			fields := strings.Fields(header)
			if len(fields) != 3 || fields[0] != id || fields[1] != "blob" {
				return errors.New("git: invalid blob header")
			}
			size, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil || size < 0 {
				return errors.New("git: invalid blob size")
			}
			body := &io.LimitedReader{R: reader, N: size}
			if err := read(id, body); err != nil {
				return err
			}
			end, err := reader.ReadByte()
			if err != nil {
				return err
			}
			if body.N != 0 || end != '\n' {
				return errors.New("git: incomplete blob")
			}
		}
		return nil
	}, args...)
	_, err = readCommandOutput(args, result, err, 0)
	return err
}
