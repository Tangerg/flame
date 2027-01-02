package process

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/sdk/go/filesystem"
	"golang.org/x/sync/errgroup"
)

const (
	indexFile         = "index"
	sharedIndexPrefix = "sharedindex."
	infoDirectory     = "info"
	objectsDirectory  = "objects"
)

const unbornHead = "ref: refs/heads/unborn\n"

type WorktreeQuery struct {
	git         Executable
	ctx         context.Context
	env, prefix []string
}

func (q WorktreeQuery) Run(input io.Reader, args ...string) (Result, error) {
	return q.git.Run(q.ctx, q.env, input, append(slices.Clone(q.prefix), args...)...)
}

// Stream lends stdout to consume and drains the rest under the same output
// limit. A read failure stops the process group before Stream returns.
func (q WorktreeQuery) Stream(input io.Reader, consume func(io.Reader) error, args ...string) (Result, error) {
	command := q.git.gitCommand(q.ctx, q.env, append(slices.Clone(q.prefix), args...)...)
	command.Stdin = input
	return q.git.run(q.ctx, command, consume)
}

// ObserveWorktree lends inspect a private index and object store. All queries
// must finish before inspect returns. Its result belongs to the caller.
func (e Executable) ObserveWorktree[T any](ctx context.Context, dir string, inspect func(WorktreeQuery) (T, error)) (_ T, err error) {
	var zero T
	prefix, env := worktreeInvocation(dir)
	q := WorktreeQuery{git: e, ctx: ctx, env: env, prefix: prefix}
	var settings Result
	var reads errgroup.Group
	reads.Go(func() (err error) {
		settings, err = q.Run(nil, "config", "--null", "--get-regexp", comparisonSettings)
		return err
	})
	worktree, err := q.worktree()
	settingsErr := reads.Wait()
	if err != nil {
		return zero, err
	}
	if worktree == nil {
		return zero, ErrNotRepo
	}
	if settingsErr != nil {
		return zero, settingsErr
	}
	view, err := newReadDirectory(worktree.Root)
	if err != nil {
		return zero, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(view)) }()
	env, err = installReadConfig(view, readViewEnvironment(env, view), settings)
	if err != nil {
		return zero, err
	}
	head := unbornHead
	if worktree.Commit != "" {
		head = worktree.Commit + "\n"
	}
	if err := os.WriteFile(filepath.Join(view, "HEAD"), []byte(head), filesystem.PrivateFileMode); err != nil {
		return zero, err
	}
	if err := installWorktreeMetadata(view, worktree.WorktreeRefs); err != nil {
		return zero, err
	}
	objects := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(filepath.Join(worktree.CommonDir, objectsDirectory))
	q.env = append(env, "GIT_WORK_TREE="+worktree.Root, `GIT_ALTERNATE_OBJECT_DIRECTORIES="`+objects+`"`)
	return inspect(q)
}

func readViewEnvironment(env []string, view string) []string {
	return append(slices.Clone(env), "GIT_DIR="+view, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_ATTR_NOSYSTEM=1")
}

func installWorktreeMetadata(view string, refs WorktreeRefs) error {
	if err := copyReadMaterial(filepath.Join(refs.GitDir, indexFile), filepath.Join(view, indexFile)); err != nil {
		return err
	}
	// Git refreshes a shared index's mtime even when only identifying it.
	// It must choose the companion after the entire index family is private.
	entries, err := os.ReadDir(refs.GitDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !sharedIndexName(name) {
			continue
		}
		if err := copyReadMaterial(filepath.Join(refs.GitDir, name), filepath.Join(view, name)); err != nil {
			return err
		}
	}
	for _, name := range []string{"attributes", "exclude"} {
		if err := copyReadMaterial(filepath.Join(refs.CommonDir, infoDirectory, name), filepath.Join(view, infoDirectory, name)); err != nil {
			return err
		}
	}
	return nil
}

func sharedIndexName(name string) bool {
	digest, ok := strings.CutPrefix(name, sharedIndexPrefix)
	if !ok || len(digest) != hex.EncodedLen(sha1.Size) && len(digest) != hex.EncodedLen(sha256.Size) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func newReadDirectory(tree string) (string, error) {
	parent, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(tree, parent); err == nil && filepath.IsLocal(rel) {
		return "", errors.New("git: inspection requires a temporary directory outside the worktree")
	}
	view, err := os.MkdirTemp(parent, "flame-git-read-*")
	if err != nil {
		return "", err
	}
	for _, dir := range []string{objectsDirectory, "refs", infoDirectory} {
		if err := os.Mkdir(filepath.Join(view, dir), filesystem.PrivateDirectoryMode); err != nil {
			return "", errors.Join(err, os.RemoveAll(view))
		}
	}
	return view, nil
}

// Only display and index interpretation settings cross into the comparison
// repository. A config rewrite between discovery and execution cannot add a
// command, hook, remote or include to this closed list.
const comparisonSettings = `^(core\.(filemode|ignorecase|symlinks|autocrlf|eol|safecrlf|trustctime|checkstat|precomposeunicode|excludesfile|attributesfile)|extensions\.objectformat)$`

func installReadConfig(view string, env []string, r Result) ([]string, error) {
	if r.ExitCode != 0 && r.ExitCode != 1 {
		return nil, fmt.Errorf("git: read comparison settings: %s", r.Stderr)
	}
	config := "[core]\nrepositoryformatversion = 0\n"
	var count int
	for entry := range bytes.SplitSeq(r.Stdout, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		key, value, ok := strings.Cut(string(entry), "\n")
		if !ok {
			return nil, errors.New("git: invalid comparison setting")
		}
		if key == "extensions.objectformat" {
			switch value {
			case "sha1":
			case "sha256":
				config = "[core]\nrepositoryformatversion = 1\n[extensions]\nobjectformat = sha256\n"
			default:
				return nil, fmt.Errorf("git: unsupported object format %q", value)
			}
			continue
		}
		n := strconv.Itoa(count)
		env = append(env, "GIT_CONFIG_KEY_"+n+"="+key, "GIT_CONFIG_VALUE_"+n+"="+value)
		count++
	}
	if err := os.WriteFile(filepath.Join(view, "config"), []byte(config), filesystem.PrivateFileMode); err != nil {
		return nil, err
	}
	return append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(count)), nil
}

func copyReadMaterial(source, destination string) (err error) {
	info, err := os.Stat(source)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("git: expected regular metadata at %q", source)
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	original, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, filesystem.PrivateFileMode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	// Git uses the index's mtime to decide whether matching file stats need a content check.
	return os.Chtimes(destination, original.ModTime(), original.ModTime())
}
