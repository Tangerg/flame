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

	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/frame/sdk/go"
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
	ListCatalog(ctx context.Context, root string, plan FileCatalogPlan) (FilePage, error)
	ListDirectory(ctx context.Context, root string, plan DirectoryListPlan) (DirectoryPage, error)
	Read(ctx context.Context, root string, plan FileReadPlan) (FileReadResult, error)
	Grep(ctx context.Context, root string, input GrepPlan) (GrepResult, error)
}

type FileListInput struct {
	CWD string
	FileCatalogSelection
	NameQuery *string
	Recursive bool
	Cursor    string
	Limit     pagination.RequestedLimit
}

type FileListCoverage struct {
	ScannedEntries  int
	ExcludedEntries int
	BudgetExhausted bool
}

type DirectoryListPlan struct {
	Path           string
	IncludeIgnored bool
	Limit          int
	After          *DirectoryPosition
}

type DirectoryPosition struct {
	Name      string
	Directory bool
	Revision  string
}

type DirectoryPage struct {
	Entries []FileEntry
	Next    *DirectoryPosition
	FileListCoverage
}

type FilePage struct {
	FileListCoverage
	Entries    []FileEntry
	NextCursor string
}

type FileReadInput struct {
	Path      string
	Range     FileLineRange
	ByteLimit FileReadByteLimit
	FromEnd   bool
}

type FileReadPlan struct {
	Path      string
	MaxBytes  int
	StartLine int
	EndLine   int
	FromEnd   bool
}

type FileReadResult struct {
	Content       string
	TotalLines    int
	StartLine     int
	EndLine       int
	Truncated     bool
	CanonicalPath string
	SHA256        string
}

type GrepInput struct {
	Path    string
	Query   string
	Limit   GrepResultLimit
	ScanAll bool
}

type GrepPlan struct {
	Path    string
	Pattern *regexp.Regexp
	Limit   int
	ScanAll bool
}

type GrepMatch struct {
	Path       string
	LineNumber int
	Text       string
}

type GrepResult struct {
	Matches  []GrepMatch
	Total    int
	Coverage GrepCoverage
}

type GrepCoverage struct {
	ScannedFiles   int
	SkippedFiles   int
	RemainingPaths int
	SourceBytes    int64
}

func (c GrepCoverage) Complete() bool { return c.SkippedFiles == 0 && c.RemainingPaths == 0 }

const (
	defaultFileListPageLimit = 1000
	directoryPageNamespace   = "workspace.directory-by-name"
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

func (f *Files) listDirectory(ctx context.Context, root, path string, input FileListInput) (FilePage, error) {
	size, err := input.Limit.Resolve(defaultFileListPageLimit)
	if err != nil {
		return FilePage{}, fmt.Errorf("%w: %w", ErrPageLimit, err)
	}
	filters := []string{root, path, strconv.FormatBool(input.IncludeIgnored)}
	anchor, err := pagination.Decode(input.Cursor, directoryPageNamespace, filters)
	if err != nil {
		return FilePage{}, fmt.Errorf("%w: %w", ErrPageCursor, err)
	}
	plan := DirectoryListPlan{Path: path, IncludeIgnored: input.IncludeIgnored, Limit: size}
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
	return FilePage{Entries: page.Entries, NextCursor: next, FileListCoverage: page.FileListCoverage}, nil
}

func (f *Files) List(ctx context.Context, input FileListInput) (FilePage, error) {
	root, err := f.scope.ResolveRoot(input.CWD)
	if err != nil {
		return FilePage{}, err
	}
	path := ""
	if input.Path != "" {
		// Listing a subdirectory dereferences it. Resolve its physical identity at
		// the application boundary just like read/search, otherwise a lexical
		// in-root symlink could make the file browser port enumerate a directory
		// outside the admitted workspace.
		path, err = f.scope.paths.ResolveExistingInRoot(root, input.Path)
		if err != nil {
			return FilePage{}, err
		}
	}
	if !input.Recursive && input.Glob == "" && input.NameQuery == nil {
		return f.listDirectory(ctx, root, path, input)
	}
	input.Path = path
	plan, err := newFileCatalogPlan(root, input)
	if err != nil {
		return FilePage{}, err
	}
	return f.files.ListCatalog(ctx, root, plan)
}

func (f *Files) Read(ctx context.Context, cwd string, input FileReadInput) (FileReadResult, error) {
	if input.Path == "" {
		return FileReadResult{}, ErrPathRequired
	}
	root, err := f.scope.ResolveRoot(cwd)
	if err != nil {
		return FileReadResult{}, err
	}
	path, err := f.scope.paths.ResolveExistingInRoot(root, input.Path)
	if err != nil {
		return FileReadResult{}, err
	}
	start, end := input.Range.Bounds()
	return f.files.Read(ctx, root, FileReadPlan{
		Path: path, StartLine: start, EndLine: end, MaxBytes: input.ByteLimit.Bytes(), FromEnd: input.FromEnd,
	})
}

func (f *Files) Grep(ctx context.Context, cwd string, input GrepInput) (GrepResult, error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return GrepResult{}, cause
	}
	if input.Query == "" {
		return GrepResult{}, ErrGrepQueryMissing
	}
	if len(input.Query) > MaxGrepQueryBytes || !utf8.ValidString(input.Query) || strings.ContainsRune(input.Query, 0) {
		return GrepResult{}, ErrInvalidGrepQuery
	}
	pattern, err := regexp.Compile(input.Query)
	if err != nil {
		return GrepResult{}, fmt.Errorf("%w: %w", ErrInvalidGrepQuery, err)
	}
	root, err := f.scope.ResolveRoot(cwd)
	if err != nil {
		return GrepResult{}, err
	}
	if input.Path != "" {
		input.Path, err = f.scope.paths.ResolveExistingInRoot(root, input.Path)
		if err != nil {
			return GrepResult{}, err
		}
	}
	return f.files.Grep(ctx, root, GrepPlan{Path: input.Path, Pattern: pattern, Limit: input.Limit.Matches(), ScanAll: input.ScanAll})
}
