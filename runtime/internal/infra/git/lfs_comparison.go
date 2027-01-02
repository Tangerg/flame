package git

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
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

func unchangedLFSFiles(query process.WorktreeQuery, directory, pathspec string) ([]string, error) {
	args := []string{"diff-files", "--raw", "--no-abbrev", "--relative", "--diff-filter=M", "-z", "--", pathspec}
	result, err := query.Run(nil, args...)
	changes, err := readCommandOutput(args, result, err, 0)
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
	result, err = query.Run(&paths, args...)
	attributes, err := readCommandOutput(args, result, err, 0)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	reader.unread = attributes
	var unchanged []string
	for _, file := range files {
		path, name, value := reader.field(), reader.field(), reader.field()
		if path != file.path || name != "filter" {
			return nil, errors.New("git: filter attributes do not match the working tree changes")
		}
		if value != lfsDriver {
			continue
		}
		match, err := file.matchesLFSPointer(query, root)
		if err != nil {
			return nil, err
		}
		if match {
			unchanged = append(unchanged, file.path)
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
	result, err := query.Run(nulTerminated(paths), args...)
	_, err = readCommandOutput(args, result, err, 0)
	return err
}

func nulTerminated(paths []string) io.Reader {
	return strings.NewReader(strings.Join(paths, "\x00") + "\x00")
}

func (f indexedFile) matchesLFSPointer(query process.WorktreeQuery, root *os.Root) (bool, error) {
	args := []string{"cat-file", "-s", f.blob}
	result, err := query.Run(nil, args...)
	encodedSize, err := readCommandOutput(args, result, err, 0)
	if err != nil {
		return false, err
	}
	size, err := strconv.ParseInt(strings.TrimSpace(string(encodedSize)), 10, 64)
	if err != nil {
		return false, fmt.Errorf("git: invalid indexed object size: %w", err)
	}
	if size >= lfsPointerByteLimit {
		return false, nil
	}
	args = []string{"cat-file", "blob", f.blob}
	result, err = query.Run(nil, args...)
	pointer, err := readCommandOutput(args, result, err, 0)
	if err != nil {
		return false, err
	}
	lines := strings.Split(string(pointer), "\n")
	if len(lines) != 4 || lines[0] != lfsPointerVersion || lines[3] != "" {
		return false, nil
	}
	digest, hasDigest := strings.CutPrefix(lines[1], lfsSHA256Prefix)
	bytesText, hasSize := strings.CutPrefix(lines[2], lfsSizePrefix)
	expectedBytes, parseErr := strconv.ParseInt(bytesText, 10, 64)
	if !hasDigest || len(digest) != hex.EncodedLen(sha256.Size) || !hasSize || parseErr != nil || expectedBytes < 0 {
		return false, nil
	}
	file, err := root.Open(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != expectedBytes {
		return false, err
	}
	hash := sha256.New()
	read, err := io.Copy(hash, file)
	return err == nil && read == expectedBytes && hex.EncodeToString(hash.Sum(nil)) == digest, err
}
