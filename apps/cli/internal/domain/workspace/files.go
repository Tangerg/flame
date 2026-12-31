package workspace

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

type FileListing struct {
	// Directory is relative to the workspace, and empty for the workspace itself.
	Directory string
	Entries   []protocol.FileEntry
	// More reports that there are entries which the listing leaves out.
	More bool
}

func (f FileListing) Validate() error {
	paths := make(map[string]struct{}, len(f.Entries))
	for index, entry := range f.Entries {
		if _, exists := paths[entry.Path]; exists {
			return fmt.Errorf("file entry %d repeats path %q", index, entry.Path)
		}
		paths[entry.Path] = struct{}{}
	}
	return nil
}

type FilesRequest struct {
	Workspace      string
	Path           string
	Glob           string
	Recursive      bool
	IncludeIgnored bool
}

// Narrowed reports that the listing is not simply what is in the folder.
func (f FilesRequest) Narrowed() bool { return f.Glob != "" || f.Recursive || f.IncludeIgnored }

func (f FilesRequest) Validate() error {
	if strings.TrimSpace(f.Workspace) == "" {
		return errors.New("file list workspace is empty")
	}
	return nil
}

// FileNames are the paths of the files below a folder, relative to it.
type FileNames struct {
	Paths []string
	// More reports that there are files which are not named.
	More bool
}

type ReadRequest struct {
	Workspace string
	Path      string
	Version   string
	// FirstLine is where to start. Zero means the start of the file.
	FirstLine int
}

func (r ReadRequest) Validate() error {
	switch {
	case strings.TrimSpace(r.Workspace) == "":
		return errors.New("file read workspace is empty")
	case strings.TrimSpace(r.Path) == "":
		return errors.New("file read path is empty")
	default:
		return nil
	}
}

// FileContent is one window of a file.
type FileContent struct {
	Path string
	// Text goes without the last line ending. It has no lines, and FirstLine is
	// zero, when not even one fits in the window.
	Text      string
	FirstLine int
	// More reports that the file goes on after the last line.
	More bool
}

func (f FileContent) Validate() error {
	if f.FirstLine == 0 && f.Text != "" {
		return errors.New("file content omitted its served window")
	}
	return nil
}

func (f FileContent) LastLine() int { return f.FirstLine + strings.Count(f.Text, "\n") }

type SearchRequest struct {
	Workspace string
	Query     string
	Path      string
}

func (s SearchRequest) Validate() error {
	if strings.TrimSpace(s.Workspace) == "" || strings.TrimSpace(s.Query) == "" {
		return errors.New("workspace search requires workspace and query")
	}
	return nil
}
