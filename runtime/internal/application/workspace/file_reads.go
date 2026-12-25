package workspace

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/samber/lo"
)

type Files struct {
	scope *Scope
	files fileBrowser
}

func NewFiles(scope *Scope, files fileBrowser) (*Files, error) {
	if scope == nil {
		return nil, errors.New("workspace: file scope is required")
	}
	if lo.IsNil(files) {
		return nil, errors.New("workspace: file browser is required")
	}
	return &Files{scope: scope, files: files}, nil
}

type FileEntryKind string

const (
	FileEntryFile    FileEntryKind = "file"
	FileEntryDir     FileEntryKind = "dir"
	FileEntrySymlink FileEntryKind = "symlink"
)

type FileEntry struct {
	Version    string
	Ignored    bool
	Path       string
	Kind       FileEntryKind
	SizeBytes  int64
	ModifiedAt time.Time
}

type FileCatalogSelection struct {
	Path           string
	Glob           string
	IncludeIgnored bool
}

type fileBrowser interface {
	ListCatalog(ctx context.Context, root session.Workspace, plan FileCatalogPlan) (FilePage, error)
	ListDirectory(ctx context.Context, root session.Workspace, plan DirectoryListPlan) (DirectoryPage, error)
	ListPaths(ctx context.Context, root session.Workspace, directory string) (FileNames, error)
	Read(ctx context.Context, root session.Workspace, plan FileReadPlan) (FileReadResult, error)
	Grep(ctx context.Context, root session.Workspace, input GrepPlan) (GrepResult, error)
}

type FileListInput struct {
	FileCatalogSelection
	NameQuery string
	Revision  string
	Recursive bool
	Cursor    string
	Limit     int
}

type FileListCoverage struct {
	ScannedEntries  int
	ExcludedEntries int
	BudgetExhausted bool
}

type DirectoryListPlan struct {
	NameQuery            NameQuery
	Path, Glob, Revision string
	IncludeIgnored       bool
	Limit                int
	After                *DirectoryPosition
}

type DirectoryPosition struct {
	Name      string
	Directory bool
	Revision  string
}

type DirectoryPage struct {
	Revision string
	Entries  []FileEntry
	Next     *DirectoryPosition
	FileListCoverage
}

type FilePage struct {
	Revision string
	FileListCoverage
	Entries    []FileEntry
	NextCursor string
}

type FileReadMode uint8

const (
	ReadText FileReadMode = iota
	ReadRaw
	VerifyFile
)

type FileReadPlan struct {
	Path                           string
	Version                        string
	MaxBytes, FirstLine, LineCount int
	FromEnd                        bool
	Mode                           FileReadMode
}

type FileReadResult struct {
	Path, Version, SHA256 string
	Size, Start, End      int64
	Content               string
	Raw                   []byte
	FirstLine, LastLine   int
	Truncated             bool
}

type SearchInput struct {
	Path, Query, Revision, Cursor                 string
	Limit                                         int
	Names, CaseSensitive, IncludeIgnored, ScanAll bool
}

type SearchPosition struct {
	Revision    string
	Index, Line int
}

type GrepPlan struct {
	Position              *SearchPosition
	Names, IncludeIgnored bool
	Path                  string
	Pattern               *regexp.Regexp
	Limit                 int
	ScanAll               bool
}

type GrepMatch struct {
	Version                string
	StartColumn, EndColumn int
	Path                   string
	LineNumber             int
	Text                   string
}

type GrepResult struct {
	Revision, NextCursor string
	Next                 *SearchPosition
	Matches              []GrepMatch
	Total                int
	Coverage             GrepCoverage
}

type GrepCoverage struct {
	ScannedFiles   int
	SkippedFiles   int
	RemainingPaths int
	SourceBytes    int64
}

func (c GrepCoverage) Complete() bool { return c.SkippedFiles == 0 && c.RemainingPaths == 0 }

const (
	searchNamespace        = "files.search"
	directoryPageNamespace = "workspace.directory-by-name"
)

const (
	DefaultFileReadBytes   = 1 << 20
	maxFileReadBytes       = 8 << 20
	MaxFileReadSourceBytes = 64 << 20
	MaxFileReadLineBytes   = maxFileReadBytes
)

const (
	DefaultGrepLimit         = 100
	MaxGrepLimit             = 1000
	MaxGrepQueryBytes        = 64 << 10
	MaxGrepResultBytes       = 8 << 20
	MaxGrepFileBytes   int64 = 8 << 20
	MaxGrepLineBytes         = 1 << 20
	MaxGrepSourceBytes       = 512 << 20
)

func (f *Files) listDirectory(ctx context.Context, root session.Workspace, path string, input FileListInput) (FilePage, error) {
	filters := []string{root.ID(), path, input.NameQuery, input.Glob, strconv.FormatBool(input.IncludeIgnored)}
	anchor, err := pagination.Decode(input.Cursor, directoryPageNamespace, filters)
	if err != nil {
		return FilePage{}, fmt.Errorf("%w: %w", ErrPageCursor, err)
	}
	plan := DirectoryListPlan{Path: path, NameQuery: NewNameQuery(input.NameQuery), Glob: input.Glob, Revision: input.Revision, IncludeIgnored: input.IncludeIgnored, Limit: input.Limit}
	if len(anchor) > 0 {
		if len(anchor) != 3 || anchor[2] == "" {
			return FilePage{}, ErrPageCursor
		}
		directory, kindErr := strconv.ParseBool(anchor[0])
		name, nameErr := base64.RawURLEncoding.DecodeString(anchor[1])
		if kindErr != nil || nameErr != nil || len(name) == 0 {
			return FilePage{}, ErrPageCursor
		}
		plan.After = &DirectoryPosition{Name: string(name), Directory: directory, Revision: anchor[2]}
	}
	page, err := f.files.ListDirectory(ctx, root, plan)
	if err != nil {
		return FilePage{}, err
	}
	next := ""
	if position := page.Next; position != nil {
		// A consumed name can contain filesystem bytes that JSON strings cannot represent.
		name := base64.RawURLEncoding.EncodeToString([]byte(position.Name))
		next, err = pagination.Encode(directoryPageNamespace, filters, []string{strconv.FormatBool(position.Directory), name, position.Revision})
		if err != nil {
			return FilePage{}, fmt.Errorf("%w: %w", ErrPageCursor, err)
		}
	}
	return FilePage{Revision: page.Revision, Entries: page.Entries, NextCursor: next, FileListCoverage: page.FileListCoverage}, nil
}

func (f *Files) List(ctx context.Context, root session.Workspace, input FileListInput) (FilePage, error) {
	var err error
	path := ""
	if input.Path != "" {
		// Listing a subdirectory dereferences it. Resolve its physical identity at
		// the application boundary just like read/search, otherwise a lexical
		// in-root symlink could make the file browser port enumerate a directory
		// outside the admitted workspace.
		path, err = f.scope.paths.ResolveExistingInRoot(root.Path(), input.Path)
		if err != nil {
			return FilePage{}, err
		}
	}
	if len(input.NameQuery) > maxNameQueryBytes {
		return FilePage{}, ErrInvalidFileNameQuery
	}
	if !input.Recursive {
		return f.listDirectory(ctx, root, path, input)
	}
	input.Path = path
	plan, err := newFileCatalogPlan(root.ID(), input)
	if err != nil {
		return FilePage{}, err
	}
	return f.files.ListCatalog(ctx, root, plan)
}

// FileNames are the paths of files that people look for by name. The files
// nearest to the directory are there when Truncated.
type FileNames struct {
	Paths     []string
	Truncated bool
}

// Names leaves out the files that are ignored.
func (f *Files) Names(ctx context.Context, root session.Workspace, directory string) (FileNames, error) {
	return f.files.ListPaths(ctx, root, directory)
}

func (f *Files) Read(ctx context.Context, root session.Workspace, input FileReadPlan) (FileReadResult, error) {
	if input.Path == "" {
		return FileReadResult{}, ErrPathRequired
	}
	if input.FirstLine < 0 || input.LineCount < 0 || input.FromEnd && input.FirstLine > 0 {
		return FileReadResult{}, ErrInvalidFileRange
	}
	if input.MaxBytes < 0 {
		return FileReadResult{}, ErrInvalidFileReadLimit
	}
	if input.MaxBytes == 0 {
		input.MaxBytes = DefaultFileReadBytes
	}
	input.MaxBytes = min(input.MaxBytes, maxFileReadBytes)
	var err error
	input.Path, err = f.scope.paths.ResolveExistingInRoot(root.Path(), input.Path)
	if err != nil {
		return FileReadResult{}, err
	}
	return f.files.Read(ctx, root, input)
}

func (f *Files) Search(ctx context.Context, root session.Workspace, in SearchInput) (GrepResult, error) {
	if err := ctx.Err(); err != nil {
		return GrepResult{}, err
	}
	if in.Query == "" || len(in.Query) > MaxGrepQueryBytes || !utf8.ValidString(in.Query) || strings.ContainsRune(in.Query, 0) {
		return GrepResult{}, ErrInvalidGrepQuery
	}
	expression := regexp.QuoteMeta(in.Query)
	if !in.CaseSensitive {
		expression = "(?i)" + expression
	}
	pattern, err := regexp.Compile(expression)
	if err != nil {
		return GrepResult{}, fmt.Errorf("%w: %w", ErrInvalidGrepQuery, err)
	}
	if in.Path != "" {
		in.Path, err = f.scope.paths.ResolveExistingInRoot(root.Path(), in.Path)
		if err != nil {
			return GrepResult{}, err
		}
	}
	filters := []string{root.ID(), in.Path, in.Query, strconv.FormatBool(in.Names), strconv.FormatBool(in.CaseSensitive), strconv.FormatBool(in.IncludeIgnored), strconv.FormatBool(in.ScanAll)}
	anchor, err := pagination.Decode(in.Cursor, searchNamespace, filters)
	if err != nil {
		return GrepResult{}, ErrPageCursor
	}
	position := SearchPosition{Revision: in.Revision}
	if len(anchor) > 0 {
		if len(anchor) != 3 || anchor[0] == "" {
			return GrepResult{}, ErrPageCursor
		}
		if in.Revision != "" && in.Revision != anchor[0] {
			return GrepResult{}, ErrWorkspaceChanged
		}
		index, indexErr := strconv.Atoi(anchor[1])
		line, lineErr := strconv.Atoi(anchor[2])
		if indexErr != nil || lineErr != nil || index < 0 || line < 0 || index == 0 && line == 0 {
			return GrepResult{}, ErrPageCursor
		}
		position = SearchPosition{Revision: anchor[0], Index: index, Line: line}
	}
	result, err := f.files.Grep(ctx, root, GrepPlan{Path: in.Path, Names: in.Names, IncludeIgnored: in.IncludeIgnored, Pattern: pattern, Limit: in.Limit, ScanAll: in.ScanAll, Position: &position})
	if err != nil {
		return GrepResult{}, err
	}
	if next := result.Next; next != nil {
		result.NextCursor, err = pagination.Encode(searchNamespace, filters, []string{result.Revision, strconv.Itoa(next.Index), strconv.Itoa(next.Line)})
		if err != nil {
			return GrepResult{}, err
		}
	}
	return result, nil
}
