package protocol

import "time"

//flame:enum
type FileKind string

const (
	FileEntryFile      FileKind = "file"
	FileEntryDirectory FileKind = "directory"
	FileEntrySymlink   FileKind = "symlink"
)

//flame:enum
type ReadMode string

const (
	ReadText ReadMode = "text"
	ReadRaw  ReadMode = "raw"
)

//flame:enum
type SearchField string

const (
	SearchName    SearchField = "name"
	SearchContent SearchField = "content"
)

//flame:enum
type PartialReason string

const (
	PartialBudget  PartialReason = "budget"
	PartialSkipped PartialReason = "skipped"
)

type ListFilesRequest struct {
	PageQuery
	WorkspaceID    string `json:"workspaceId"`
	Directory      string `json:"directory"`
	Revision       string `json:"revision,omitempty"`
	IncludeIgnored bool   `json:"includeIgnored,omitzero"`
	Recursive      bool   `json:"recursive,omitzero"`
	Glob           string `json:"glob,omitempty"`
	NameQuery      string `json:"nameQuery,omitempty"`
}

type ListFilePathsRequest struct {
	WorkspaceID string `json:"workspaceId"`
	Directory   string `json:"directory,omitempty"`
}

// FileFocus selects a line to open. Before is the preferred number of
// preceding lines when the file is too large for a single window.
type FileFocus struct {
	Line   int `json:"line"`
	Before int `json:"before,omitzero"`
}

type ReadFileRequest struct {
	WorkspaceID string     `json:"workspaceId"`
	Path        string     `json:"path"`
	Version     string     `json:"version,omitempty"`
	Mode        ReadMode   `json:"mode"`
	FirstLine   *int       `json:"firstLine,omitzero"`
	Focus       *FileFocus `json:"focus,omitzero"`
	LineCount   *int       `json:"lineCount,omitzero"`
	ByteLimit   *int       `json:"byteLimit,omitzero"`
	FromEnd     bool       `json:"fromEnd,omitzero"`
}

type SearchFilesRequest struct {
	PageQuery
	WorkspaceID    string      `json:"workspaceId"`
	Query          string      `json:"query"`
	In             SearchField `json:"in"`
	Directory      string      `json:"directory,omitempty"`
	CaseSensitive  bool        `json:"caseSensitive,omitzero"`
	IncludeIgnored bool        `json:"includeIgnored,omitzero"`
	ScanAll        bool        `json:"scanAll,omitzero"`
	Revision       string      `json:"revision,omitempty"`
}

type FileEntry struct {
	Path       string    `json:"path"`
	Kind       FileKind  `json:"kind"`
	Version    string    `json:"version"`
	Bytes      string    `json:"bytes,omitempty"`
	ModifiedAt time.Time `json:"modifiedAt,omitzero"`
	Ignored    bool      `json:"ignored"`
}

type Files struct {
	Page[FileEntry]
	Revision        string `json:"revision"`
	Directory       string `json:"directory"`
	Scanned         int    `json:"scanned"`
	Excluded        int    `json:"excluded"`
	BudgetExhausted bool   `json:"budgetExhausted"`
}

// FilePaths names the files below a directory, for a client that searches them
// while people type. When Truncated, those deepest in it are missing.
type FilePaths struct {
	Paths     []string `json:"paths"`
	Truncated bool     `json:"truncated"`
}

type Range struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type FileRead struct {
	Path      string   `json:"path"`
	Version   string   `json:"version"`
	SHA256    string   `json:"sha256"`
	MediaType string   `json:"mediaType"`
	Bytes     string   `json:"bytes"`
	Range     Range    `json:"range"`
	Text      *string  `json:"text,omitzero"`
	File      *Content `json:"file,omitzero"`
	FirstLine int      `json:"firstLine,omitzero"`
	LastLine  int      `json:"lastLine,omitzero"`
	Truncated bool     `json:"truncated"`
}

type Match struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Span    *Span  `json:"span,omitzero"`
	Excerpt string `json:"excerpt"`
}

type Search struct {
	Page[Match]
	Revision     string `json:"revision"`
	ScannedPaths int    `json:"scannedPaths"`
	// SkippedFiles counts files that are too large or not text, and files and
	// folders that cannot be opened.
	SkippedFiles   int           `json:"skippedFiles"`
	SourceBytes    string        `json:"sourceBytes"`
	RemainingPaths int           `json:"remainingPaths"`
	Partial        bool          `json:"partial"`
	Reason         PartialReason `json:"reason,omitzero"`
}
