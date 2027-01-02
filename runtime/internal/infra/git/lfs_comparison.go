package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/sdk/go/capture"
)

const (
	lfsDriver           = "lfs"
	lfsPointerVersion   = "version https://git-lfs.github.com/spec/v1"
	lfsSHA256Prefix     = "oid sha256:"
	lfsSizePrefix       = "size "
	lfsPointerByteLimit = 1024
	regularFileMode     = "100644"
	executableFileMode  = "100755"
)

type indexedFile struct {
	path string
	blob string
}

func unchangedLFSFiles(ctx context.Context, query process.WorktreeQuery, directory, pathspec string) ([]string, error) {
	args := []string{"diff-files", "--raw", "--no-abbrev", "--relative", "--diff-filter=M", "-z", "--", pathspec}
	changes, err := privateRead(query, nil, args...)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	reader := changeSummaryReader{unread: changes}
	var paths bytes.Buffer
	var files []indexedFile
	for len(reader.unread) != 0 {
		header := strings.Fields(reader.field())
		path := reader.field()
		if len(header) != rawChangeFields || path == "" {
			return nil, errors.New("git: malformed working tree change")
		}
		mode := header[1]
		if header[0] != ":"+mode || mode != regularFileMode && mode != executableFileMode {
			continue
		}
		files = append(files, indexedFile{path: path, blob: header[2]})
		paths.WriteString(path)
		paths.WriteByte(0)
	}
	if len(files) == 0 {
		return nil, nil
	}
	args = []string{"check-attr", "-z", "--stdin", "filter"}
	attributes, err := privateRead(query, &paths, args...)
	if err != nil {
		return nil, err
	}
	reader.unread = attributes
	pathsByBlob := make(map[string][]string)
	var ids []string
	for _, file := range files {
		path, name, value := reader.field(), reader.field(), reader.field()
		if path != file.path || name != "filter" {
			return nil, errors.New("git: filter attributes do not match the working tree changes")
		}
		if value != lfsDriver {
			continue
		}
		if _, found := pathsByBlob[file.blob]; !found {
			ids = append(ids, file.blob)
		}
		pathsByBlob[file.blob] = append(pathsByBlob[file.blob], path)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	pointers, err := readLFSPointers(query, ids)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	buffer := make([]byte, 32<<10)
	var unchanged []string
	for id, pointer := range pointers {
		for _, path := range pathsByBlob[id] {
			match, err := pointer.matches(ctx, root, path, buffer)
			if err != nil {
				return nil, err
			}
			if match {
				unchanged = append(unchanged, path)
			}
		}
	}
	return unchanged, nil
}

// The private index can retain this equality while Git compares it against the requested baseline.
func assumeUnchanged(query process.WorktreeQuery, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	args := []string{"update-index", "--assume-unchanged", "-z", "--stdin"}
	_, err := privateRead(query, nulTerminated(paths), args...)
	return err
}

func nulTerminated(paths []string) io.Reader {
	return strings.NewReader(strings.Join(paths, "\x00") + "\x00")
}

type lfsPointer struct {
	digest string
	size   int64
}

// A filter attribute alone does not make an indexed object a pointer.
// Ask for sizes first so ordinary assets stay out of the batch.
func readLFSPointers(query process.WorktreeQuery, ids []string) (map[string]lfsPointer, error) {
	input := strings.NewReader(strings.Join(ids, "\n") + "\n")
	sizes, err := privateRead(query, input, "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, err
	}
	small := ids[:0]
	for _, id := range ids {
		line, rest, _ := bytes.Cut(sizes, []byte{'\n'})
		sizes = rest
		size, err := strconv.ParseInt(string(line), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("git: invalid indexed object size: %w", err)
		}
		if size < lfsPointerByteLimit {
			small = append(small, id)
		}
	}
	pointers := make(map[string]lfsPointer)
	err = readBlobs(query, small, func(id string, blob *io.LimitedReader) error {
		data, err := io.ReadAll(blob)
		if err != nil {
			return err
		}
		lines := strings.Split(string(data), "\n")
		if len(lines) != 4 || lines[0] != lfsPointerVersion || lines[3] != "" {
			return nil
		}
		digest, hasDigest := strings.CutPrefix(lines[1], lfsSHA256Prefix)
		bytesText, hasSize := strings.CutPrefix(lines[2], lfsSizePrefix)
		size, err := strconv.ParseInt(bytesText, 10, 64)
		if hasDigest && len(digest) == hex.EncodedLen(sha256.Size) && hasSize && err == nil && size >= 0 {
			pointers[id] = lfsPointer{digest: digest, size: size}
		}
		return nil
	})
	return pointers, err
}

func (p lfsPointer) matches(ctx context.Context, root *os.Root, path string, buffer []byte) (bool, error) {
	file, err := root.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != p.size {
		return false, err
	}
	hash := sha256.New()
	read, err := io.CopyBuffer(hash, capture.NewReader(ctx, file), buffer)
	return err == nil && read == p.size && hex.EncodeToString(hash.Sum(nil)) == p.digest, err
}
