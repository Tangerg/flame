package attachment

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/dustin/go-humanize"
)

const (
	completionResultLimit = 50
	maxVisitedEntries     = 100_000
)

type Resolver struct {
	root     string
	maxBytes int64
}

type PathMatch struct {
	Path    string
	Detail  string
	Matched []int
	score   int
}

func New(root string) (*Resolver, error) {
	abs, err := filesystem.CanonicalPath(root)
	if err != nil {
		return nil, fmt.Errorf("could not use the folder %s: %w", root, localfile.Unusable(err))
	}
	return &Resolver{root: abs, maxBytes: authoring.MaxAttachmentBytes}, nil
}

func (r *Resolver) Resolve(ctx context.Context, input string) (authoring.Attachment, error) {
	if err := context.Cause(ctx); err != nil {
		return authoring.Attachment{}, err
	}
	if strings.TrimSpace(input) == "" {
		return authoring.Attachment{}, errors.New("name a file to attach")
	}
	canonical, info, header, err := r.inspect(input)
	if err != nil {
		return authoring.Attachment{}, fmt.Errorf("could not attach %s: %w", input, localfile.Unusable(err))
	}
	file, ok := r.project(canonical, info, header)
	if !ok {
		return authoring.Attachment{}, fmt.Errorf("could not attach %s: only text and images can be attached", input)
	}
	return file, nil
}

func (r *Resolver) inspect(input string) (string, fs.FileInfo, []byte, error) {
	canonical, err := r.canonicalPath(input)
	if err != nil {
		return "", nil, nil, err
	}
	file, info, err := filesystem.OpenFile(canonical, r.maxBytes)
	if err != nil {
		return "", nil, nil, err
	}
	defer func() { _ = file.Close() }()
	header, err := readAttachmentHeader(file)
	if err != nil {
		return "", nil, nil, err
	}
	if err := filesystem.VerifyPathVersion(file, info, canonical); err != nil {
		return "", nil, nil, err
	}
	return canonical, info, header, nil
}

// http.DetectContentType considers at most this many leading bytes.
const contentSniffBytes = 512

func readAttachmentHeader(file io.Reader) ([]byte, error) {
	header := make([]byte, contentSniffBytes)
	n, err := io.ReadFull(file, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	return header[:n], nil
}

func (r *Resolver) project(canonical string, info fs.FileInfo, header []byte) (authoring.Attachment, bool) {
	format := attachmentFormatFor(canonical, header)
	mimeType, kind := format.mime, format.kind
	if kind == "" {
		return authoring.Attachment{}, false
	}
	name := filepath.Base(canonical)
	if relative, ok := r.relative(canonical); ok {
		name = relative
	}
	digest := (attachmentIdentity{
		canonicalPath: canonical,
		size:          info.Size(),
		modifiedAt:    info.ModTime().UnixNano(),
	}).digest()
	return authoring.Attachment{
		ID: "att_" + hex.EncodeToString(digest[:8]), Kind: kind, Name: filepath.ToSlash(name),
		Path: canonical, MimeType: mimeType, Size: info.Size(),
	}, true
}

type attachmentIdentity struct {
	canonicalPath string
	size          int64
	modifiedAt    int64
}

func (i attachmentIdentity) digest() [sha256.Size]byte {
	digest := sha256.New()
	for _, field := range []string{
		i.canonicalPath,
		strconv.FormatInt(i.size, 10),
		strconv.FormatInt(i.modifiedAt, 10),
	} {
		_, _ = digest.Write(binary.AppendUvarint(nil, uint64(len(field))))
		_, _ = io.WriteString(digest, field)
	}
	var value [sha256.Size]byte
	copy(value[:], digest.Sum(nil))
	return value
}

func attachmentKind(mimeType string) (protocol.InputKind, bool) {
	switch {
	case authoring.IsImageMediaType(mimeType):
		return protocol.InputImage, true
	case flamemodel.IsTextAttachment(mimeType):
		return protocol.InputAttachment, true
	default:
		return "", false
	}
}

func (r *Resolver) Complete(ctx context.Context, query string) ([]PathMatch, error) {
	search := completionSearch{
		ctx: ctx, root: r.root, maxBytes: r.maxBytes,
		query: filepath.ToSlash(strings.TrimSpace(query)), maxVisited: maxVisitedEntries,
		matches: make([]PathMatch, 0, completionResultLimit),
	}
	err := search.walk()
	if err != nil {
		return nil, fmt.Errorf("could not search the folder %s: %w", r.root, localfile.Unusable(err))
	}
	slices.SortStableFunc(search.matches, func(a, b PathMatch) int {
		if a.score != b.score {
			return b.score - a.score
		}
		if len(a.Path) != len(b.Path) {
			return len(a.Path) - len(b.Path)
		}
		return strings.Compare(a.Path, b.Path)
	})
	return slices.Clone(search.matches[:min(len(search.matches), completionResultLimit)]), nil
}

type completionSearch struct {
	ctx        context.Context
	root       string
	query      string
	maxBytes   int64
	maxVisited int
	visited    int
	matches    []PathMatch
}

func (c *completionSearch) walk() (err error) {
	root, err := os.OpenRoot(c.root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if c.maxVisited <= 0 {
		return nil
	}
	c.visited = 1
	pendingDirectories := []string{"."}
	for len(pendingDirectories) > 0 && c.visited < c.maxVisited {
		if cause := context.Cause(c.ctx); cause != nil {
			return cause
		}
		directory := pendingDirectories[0]
		pendingDirectories[0] = ""
		pendingDirectories = pendingDirectories[1:]
		entries, readErr := readCompletionDirectory(root, directory, c.maxVisited-c.visited)
		if readErr != nil {
			if directory == "." {
				return readErr
			}
			continue
		}
		for _, entry := range entries {
			if cause := context.Cause(c.ctx); cause != nil {
				return cause
			}
			c.visited++
			candidate := filepath.Join(directory, entry.Name())
			if entry.IsDir() {
				if !ignoredDirectory(entry.Name()) {
					pendingDirectories = append(pendingDirectories, candidate)
				}
				continue
			}
			c.visitFile(candidate, entry)
		}
	}
	return nil
}

func readCompletionDirectory(root *os.Root, name string, maximumEntries int) (_ []os.DirEntry, err error) {
	if maximumEntries <= 0 {
		return nil, nil
	}
	directory, _, err := filesystem.OpenDirectoryAt(root, name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	entries, err := directory.ReadDir(maximumEntries + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if len(entries) > maximumEntries {
		entries = entries[:maximumEntries]
	}
	slices.SortFunc(entries, func(left, right os.DirEntry) int {
		return strings.Compare(left.Name(), right.Name())
	})
	return entries, nil
}

func (c *completionSearch) visitFile(relative string, entry os.DirEntry) {
	if entry.Type()&os.ModeSymlink != 0 {
		return
	}
	info, ok := completionFileInfo(entry, c.maxBytes)
	if !ok {
		return
	}
	relative = filepath.ToSlash(relative)
	// Oolong owns how well a name answers a query, and its offsets are what the
	// completion widget highlights, so producing them anywhere else would leave
	// the ranking and the highlight free to disagree.
	match, matched := fuzzy.Score(c.query, relative)
	if matched {
		c.matches = append(c.matches, PathMatch{
			Path: relative, Detail: humanize.IBytes(uint64(info.Size())),
			Matched: match.At, score: match.Score,
		})
	}
}

func completionFileInfo(entry fs.DirEntry, maxBytes int64) (fs.FileInfo, bool) {
	info, err := entry.Info()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, false
	}
	return info, true
}

func (r *Resolver) canonicalPath(input string) (string, error) {
	if input == "~" || strings.HasPrefix(input, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if input == "~" {
			input = home
		} else {
			input = home + string(filepath.Separator) + strings.TrimPrefix(input, "~/")
		}
	}
	return filesystem.ResolvePath(r.root, input)
}

func (r *Resolver) relative(path string) (string, bool) {
	relative, err := filepath.Rel(r.root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return relative, true
}

type attachmentFormat struct {
	mime string
	kind protocol.InputKind
}

var namedFormats = map[string]attachmentFormat{
	".go":   {"text/x-go", protocol.InputAttachment},
	".md":   {"text/markdown", protocol.InputAttachment},
	".txt":  {"text/plain", protocol.InputAttachment},
	".json": {"application/json", protocol.InputAttachment},
	".yaml": {"application/yaml", protocol.InputAttachment},
	".yml":  {"application/yaml", protocol.InputAttachment},
	".toml": {"application/toml", protocol.InputAttachment},
	".xml":  {"application/xml", protocol.InputAttachment},
	".csv":  {"text/csv", protocol.InputAttachment},
	".js":   {"text/javascript", protocol.InputAttachment},
	".jsx":  {"text/jsx", protocol.InputAttachment},
	".ts":   {"text/typescript", protocol.InputAttachment},
	".tsx":  {"text/tsx", protocol.InputAttachment},
	".py":   {"text/x-python", protocol.InputAttachment},
	".rs":   {"text/x-rust", protocol.InputAttachment},
	".sh":   {"text/x-shellscript", protocol.InputAttachment},
	".png":  {"image/png", protocol.InputImage},
	".jpg":  {"image/jpeg", protocol.InputImage},
	".jpeg": {"image/jpeg", protocol.InputImage},
	".gif":  {"image/gif", protocol.InputImage},
	".webp": {"image/webp", protocol.InputImage},
	".svg":  {"image/svg+xml", protocol.InputImage},
}

func attachmentFormatFor(path string, header []byte) attachmentFormat {
	ext := strings.ToLower(filepath.Ext(path))
	if format, ok := namedFormats[ext]; ok {
		return format
	}
	media := mime.TypeByExtension(ext)
	if media == "" {
		media = http.DetectContentType(header)
	}
	if base, _, err := mime.ParseMediaType(media); err == nil {
		media = base
	}
	for _, declared := range namedFormats {
		if declared.mime == media {
			return declared
		}
	}
	kind, _ := attachmentKind(media)
	return attachmentFormat{mime: media, kind: kind}
}

func ignoredDirectory(name string) bool {
	switch name {
	case ".git", ".hg", ".svn", ".cache", "node_modules", "vendor":
		return true
	default:
		return false
	}
}
