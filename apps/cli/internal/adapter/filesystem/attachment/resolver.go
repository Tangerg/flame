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
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const maxListedEntries = 100_000

type Resolver struct {
	root     string
	maxBytes int64
}

func New(root string) (*Resolver, error) {
	canonical, err := filesystem.DirectoryResolver{}.ResolveExistingDir(root)
	if err != nil {
		return nil, fmt.Errorf("could not use the folder %s: %w", root, localfile.Unusable(err))
	}
	return &Resolver{root: canonical, maxBytes: authoring.MaxAttachmentBytes}, nil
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

// Root is the folder that relative paths start from.
func (r *Resolver) Root() string { return r.root }

// Names lists the files below the root level by level, so the nearest ones are
// there when it has too many.
func (r *Resolver) Names(ctx context.Context) (_ workspace.FileNames, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("could not list the folder %s: %w", r.root, localfile.Unusable(err))
		}
	}()
	root, err := os.OpenRoot(r.root)
	if err != nil {
		return workspace.FileNames{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	var names workspace.FileNames
	left := maxListedEntries
	for pending := []string{"."}; len(pending) > 0 && !names.More; pending = pending[1:] {
		if err := context.Cause(ctx); err != nil {
			return workspace.FileNames{}, err
		}
		folder := pending[0]
		entries, more, err := readFolder(root, folder, left)
		if err != nil && folder != "." {
			continue
		}
		if err != nil {
			return workspace.FileNames{}, err
		}
		left, names.More = left-len(entries), more
		for _, entry := range entries {
			switch name := path.Join(folder, entry.Name()); {
			case entry.IsDir() && !ignoredDirectory(entry.Name()):
				pending = append(pending, name)
			case entry.Type().IsRegular():
				names.Paths = append(names.Paths, name)
			}
		}
	}
	return names, nil
}

func readFolder(root *os.Root, name string, limit int) (_ []fs.DirEntry, more bool, err error) {
	folder, _, err := filesystem.OpenDirectoryAt(root, name)
	if err != nil {
		return nil, false, err
	}
	defer func() { err = errors.Join(err, folder.Close()) }()
	entries, err := folder.ReadDir(limit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	shown := min(len(entries), limit)
	return entries[:shown], shown < len(entries), nil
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
