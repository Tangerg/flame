package terminal

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
)

// fileFolder is where a search for files starts: a workspace of Runtime, or the
// path of a folder in there. Without a workspace the path is one of this machine.
type fileFolder struct{ workspace, path string }

func (f fileFolder) name() string { return workspaceName(cmp.Or(f.path, f.workspace)) }

// fileNames keeps the names below the folder that was searched last, so that
// every key of a search is answered from memory.
type fileNames struct {
	tasks  taskRunner
	list   func(context.Context, fileFolder) (workspace.FileNames, error)
	folder fileFolder
	known  *namedFiles
	read   time.Time
	// redo repeats the last search.
	redo func()
}

// fileNamesAge is how old names can be before a search reads them again.
const fileNamesAge = 5 * time.Second

// search returns the files that are known, or nil before the first answer. It
// reads old names again, and redo runs when others arrive.
func (f *fileNames) search(folder fileFolder, redo func()) *namedFiles {
	if folder != f.folder {
		f.tasks.operations.Cancel(fileNamesOperation)
		f.folder, f.known = folder, nil
	}
	f.redo = redo
	if (f.known == nil || time.Since(f.read) > fileNamesAge) && !f.tasks.operations.Active(fileNamesOperation) {
		f.tasks.application(fileNamesOperation, func(ctx context.Context) (*namedFiles, error) {
			names, err := f.list(ctx, folder)
			return newNamedFiles(names, err), ctx.Err()
		}, func(read *namedFiles, err error) {
			if err != nil {
				return
			}
			f.read = time.Now()
			if !f.known.equal(read) {
				f.known = read
				f.redo()
			}
		})
	}
	return f.known
}

// absence says why there is nothing to choose, unless only the query is to blame.
func (f *fileNames) absence(query string) string {
	if query == "" {
		return "This folder is empty"
	}
	if limit := f.known.limit(); limit != "" {
		return "No matches in " + limit
	}
	return ""
}

// namedFiles are the files below a folder and the folders that they are in,
// both with the nearest ones first and the hidden ones last.
type namedFiles struct {
	files, folders []namedFile
	// more reports that there are files which are not among them.
	more bool
	err  error
}

func newNamedFiles(names workspace.FileNames, err error) *namedFiles {
	read := &namedFiles{files: make([]namedFile, 0, len(names.Paths)), more: names.More, err: err}
	known := make(map[string]bool)
	for _, path := range names.Paths {
		if strings.IndexFunc(path, unicode.IsControl) >= 0 {
			continue
		}
		read.files = append(read.files, newNamedFile(path))
		for end := strings.LastIndexByte(path, '/'); end >= 0 && !known[path[:end+1]]; end = strings.LastIndexByte(path[:end], '/') {
			known[path[:end+1]] = true
			read.folders = append(read.folders, newNamedFile(path[:end+1]))
		}
	}
	slices.SortFunc(read.files, namedFile.compare)
	slices.SortFunc(read.folders, namedFile.compare)
	return read
}

func (n *namedFiles) equal(other *namedFiles) bool {
	same := func(a, b namedFile) bool { return a.path == b.path }
	return n != nil && n.more == other.more && (n.err == nil) == (other.err == nil) && slices.EqualFunc(n.files, other.files, same)
}

// limit names what was searched if that is not everything.
func (n *namedFiles) limit() string {
	if n == nil || !n.more {
		return ""
	}
	return "the nearest " + format.Thousands(int64(len(n.files))) + " files"
}

func (n *namedFiles) has(name namedFile) bool {
	if n == nil {
		return false
	}
	named := n.files
	if strings.HasSuffix(name.path, "/") {
		named = n.folders
	}
	_, found := slices.BinarySearchFunc(named, name, namedFile.compare)
	return found
}

// namedFile is a path to search for. That of a folder ends in a slash.
type namedFile struct {
	path string
	// folded is the path without capitals, unless that would move its bytes.
	folded string
	// name is where the last part starts. People type it more often than the
	// folders before it.
	name int
	// far counts the folders above a file. A hidden one is farther than any other.
	far int
}

const hiddenFar = 1 << 16

func newNamedFile(path string) namedFile {
	above := strings.TrimSuffix(path, "/")
	file := namedFile{path: path, folded: strings.ToLower(path), name: strings.LastIndexByte(above, '/') + 1, far: strings.Count(above, "/")}
	if len(file.folded) != len(path) {
		file.folded = path
	}
	if strings.HasPrefix(path, ".") || strings.Contains(path, "/.") {
		file.far += hiddenFar
	}
	return file
}

func (f namedFile) compare(other namedFile) int {
	return cmp.Or(cmp.Compare(f.far, other.far), strings.Compare(f.folded, other.folded), strings.Compare(f.path, other.path))
}

// text is what a query is compared with. Capitals only count if it has some.
func (f namedFile) text(query string) string {
	if strings.IndexFunc(query, unicode.IsUpper) < 0 {
		return f.folded
	}
	return f.path
}

// matched returns the bytes of the path that answer a query.
func (f namedFile) matched(query string) []int {
	path := f.text(query)
	whole, _ := fuzzy.Score(query, path)
	name, ok := fuzzy.Score(query, path[f.name:])
	if !ok || name.Score < whole.Score {
		return whole.At
	}
	for i := range name.At {
		name.At[i] += f.name
	}
	return name.At
}

// rankFiles returns the files that answer a query, the best one first.
func rankFiles(files []namedFile, query string) []namedFile {
	if query == "" {
		return files
	}
	type rankedFile struct {
		namedFile
		score int
		// rest is how much a name has beside the query, or nothing that counts
		// if the query is not in the name.
		rest int
	}
	var ranked []rankedFile
	matcher := fuzzy.NewMatcher(query)
	for _, file := range files {
		path := file.text(query)
		score, found := matcher.BestScore([]string{path})
		if !found {
			continue
		}
		match := rankedFile{namedFile: file, score: score, rest: math.MaxInt}
		if name, named := matcher.BestScore([]string{path[file.name:]}); named && name >= score {
			match.score, match.rest = name, len(path)-file.name-len(query)
		}
		ranked = append(ranked, match)
	}
	slices.SortFunc(ranked, func(a, b rankedFile) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.rest, b.rest), a.compare(b.namedFile))
	})
	found := make([]namedFile, len(ranked))
	for i, file := range ranked {
		found[i] = file.namedFile
	}
	return found
}
