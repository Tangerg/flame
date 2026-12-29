package main

import (
	"bytes"
	jsonv1 "encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	modzip "golang.org/x/mod/zip"
)

const gitExecutable = "git"

// The proxy builds from tooling alone, so it owns its published modes instead of importing them.
const (
	publishedDirectoryMode = 0o755
	publishedFileMode      = 0o644
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Field names are fixed by the GOPROXY protocol's $version.info document.
type versionInfo struct {
	Version string `json:"Version"`
	Time    string `json:"Time"`
}

type publication struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

func run() error {
	var repository, commit, directory, output string
	flag.StringVar(&repository, "repository", "", "Git source repository")
	flag.StringVar(&commit, "commit", "", "full commit ID that freezes the module")
	flag.StringVar(&directory, "directory", "", "module directory within the commit")
	flag.StringVar(&output, "output", "", "new file proxy directory")
	flag.Parse()
	if repository == "" || commit == "" || directory == "" || output == "" {
		return errors.New("module proxy: repository, commit, directory and output are required")
	}
	published, err := publish(repository, commit, directory, output)
	if err != nil {
		return err
	}
	return jsonv1.NewEncoder(os.Stdout).Encode(published)
}

// publish writes the module at commit:directory as the pseudo-version Go
// derives from that commit, so an export names exactly the source it ships.
func publish(repository, commit, directory, output string) (publication, error) {
	git := func(args ...string) ([]byte, error) {
		return exec.Command(gitExecutable, append([]string{"-C", repository}, args...)...).Output()
	}
	if len(commit) != 40 || strings.Trim(commit, "0123456789abcdef") != "" {
		return publication{}, errors.New("module proxy: expected a full commit ID")
	}
	committed, err := git("show", "-s", "--format=%ct", commit+"^{commit}")
	if err != nil {
		return publication{}, fmt.Errorf("module proxy: resolve commit: %w", err)
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(string(committed)), 10, 64)
	if err != nil {
		return publication{}, fmt.Errorf("module proxy: read commit time: %w", err)
	}
	tree, err := git("rev-parse", commit+":"+directory)
	if err != nil {
		return publication{}, fmt.Errorf("module proxy: resolve module directory: %w", err)
	}
	manifest, err := git("show", commit+":"+path.Join(directory, "go.mod"))
	if err != nil {
		return publication{}, fmt.Errorf("module proxy: read frozen manifest: %w", err)
	}
	modulePath := modfile.ModulePath(manifest)
	moment := time.Unix(seconds, 0).UTC()
	version := module.Version{Path: modulePath, Version: module.PseudoVersion("v0", "", moment, commit[:12])}
	if err := module.Check(version.Path, version.Version); err != nil {
		return publication{}, err
	}
	var archive bytes.Buffer
	if err := archiveModule(&archive, version, repository, strings.TrimSpace(string(tree))); err != nil {
		return publication{}, err
	}
	info, err := jsonv1.Marshal(versionInfo{Version: version.Version, Time: moment.Format(time.RFC3339)})
	if err != nil {
		return publication{}, err
	}
	escapedPath, err := module.EscapePath(version.Path)
	if err != nil {
		return publication{}, err
	}
	escapedVersion, err := module.EscapeVersion(version.Version)
	if err != nil {
		return publication{}, err
	}
	if err := os.Mkdir(output, publishedDirectoryMode); err != nil {
		return publication{}, err
	}
	target := filepath.Join(output, escapedPath, "@v")
	if err := os.MkdirAll(target, publishedDirectoryMode); err != nil {
		return publication{}, err
	}
	for suffix, data := range map[string][]byte{".zip": archive.Bytes(), ".mod": manifest, ".info": append(info, '\n')} {
		if err := os.WriteFile(filepath.Join(target, escapedVersion+suffix), data, publishedFileMode); err != nil {
			return publication{}, err
		}
	}
	return publication{Path: version.Path, Version: version.Version}, nil
}

func archiveModule(writer io.Writer, version module.Version, repository, tree string) error {
	command := exec.Command(gitExecutable, "rev-parse", "--path-format=absolute", "--git-common-dir")
	command.Dir = repository
	data, err := command.Output()
	if err != nil {
		return fmt.Errorf("module proxy: locate Git source store: %w", err)
	}
	common := strings.TrimSpace(string(data))
	if !filepath.IsAbs(common) || filepath.Base(common) != ".git" {
		return errors.New("module proxy: source must belong to a standard Git checkout")
	}
	// x/mod recognizes the primary checkout, while linked worktrees identify a
	// private Git directory. The shared store owns the same immutable tree.
	return modzip.CreateFromVCS(writer, version, filepath.Dir(common), tree, "")
}
