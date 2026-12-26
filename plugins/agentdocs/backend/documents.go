package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/plugins/agentdocs/internal/contract"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/repository"
)

// byteLimit is for all documents together, because every model call repeats them.
const byteLimit = 32 << 10

// A place holds one document at most: the first of its paths that exists.
type place struct {
	// boundary keeps a link in a cloned repository from giving the model
	// provider any other file of the user.
	boundary string
	paths    []string
}

// places are in the order in which the model reads them, the most general first.
func places(home, directory string) ([]place, error) {
	root, err := repository.Root(directory)
	if err != nil {
		return nil, err
	}
	directories, err := repository.Descent(root, directory)
	if err != nil {
		return nil, err
	}
	found := []place{ours(home, home), shared(home, filepath.Join(home, ".agents"))}
	for _, directory := range directories {
		found = append(found, ours(root, directory), shared(root, directory))
	}
	return found, nil
}

func ours(boundary, directory string) place {
	return place{boundary: boundary, paths: []string{filepath.Join(directory, identity.AuthoredDirectory, "AGENTS.md")}}
}

func shared(boundary, directory string) place {
	return place{boundary: boundary, paths: []string{filepath.Join(directory, "AGENTS.md"), filepath.Join(directory, "agents.md")}}
}

type document struct {
	path  string
	found os.FileInfo
}

func (p place) document() (document, bool, error) {
	for _, path := range p.paths {
		found, err := filesystem.At(path).Stat()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return document{}, false, unusable(path, err)
		}
		location, err := filesystem.ResolveInside(p.boundary, path)
		if errors.Is(err, filesystem.ErrOutside) {
			return document{}, false, fmt.Errorf("%s is a link to a file outside of %s", path, p.boundary)
		}
		if err != nil {
			return document{}, false, unusable(path, err)
		}
		return document{path: location.Path(), found: found}, true, nil
	}
	return document{}, false, nil
}

func unusable(path string, err error) error {
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		err = failed.Err
	}
	return fmt.Errorf("%s cannot be used: %w", path, err)
}

func (d document) read(ctx context.Context) (string, error) {
	content, err := filesystem.At(d.path).Expect(d.found).Read(ctx, byteLimit)
	if err != nil {
		return "", unusable(d.path, err)
	}
	if !utf8.Valid(content) {
		return "", unusable(d.path, errors.New("it is not UTF-8 text"))
	}
	return strings.TrimSpace(string(content)), nil
}

// documents apply in one directory. One that several paths lead to is listed once.
type documents []document

func find(home, directory string) (documents, error) {
	directory, err := filesystem.CanonicalDirectory(directory)
	if err != nil {
		return nil, err
	}
	places, err := places(home, directory)
	if err != nil {
		return nil, err
	}
	var found documents
	for _, place := range places {
		next, exists, err := place.document()
		if err != nil {
			return nil, err
		}
		if exists && !slices.ContainsFunc(found, func(known document) bool { return known.path == next.path }) {
			found = append(found, next)
		}
	}
	return found, nil
}

func (d documents) bytes() (total int64) {
	for _, document := range d {
		total += document.found.Size()
	}
	return total
}

func (d documents) describe() contract.Documents {
	described := contract.Documents{Documents: make([]contract.Document, len(d)), Bytes: d.bytes(), Limit: byteLimit}
	for index, document := range d {
		described.Documents[index] = contract.Document{Path: document.path, Bytes: document.found.Size()}
	}
	return described
}

func (d documents) instructions(ctx context.Context) (string, error) {
	if total := d.bytes(); total > byteLimit {
		longest := slices.MaxFunc(d, func(a, b document) int { return cmp.Compare(a.found.Size(), b.found.Size()) })
		return "", fmt.Errorf("the documents for this folder have %d bytes and the model gets at most %d; the longest is %s with %d bytes",
			total, byteLimit, longest.path, longest.found.Size())
	}
	var sections []string
	for _, document := range d {
		text, err := document.read(ctx)
		if err != nil {
			return "", err
		}
		if text != "" {
			sections = append(sections, "<!-- From: "+document.path+" -->\n"+text)
		}
	}
	if len(sections) == 0 {
		return "", nil
	}
	return "## Instructions from AGENTS.md\n\n" + strings.Join(sections, "\n\n"), nil
}
