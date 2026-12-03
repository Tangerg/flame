package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/module"
	modzip "golang.org/x/mod/zip"
)

const (
	goModFile         = "go.mod"
	gitExecutable     = "git"
	versionInfoSuffix = ".info"
)

// The proxy builds before any candidate module exists, so it owns its published modes instead of importing them.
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

type publication struct {
	repository, tree, timestamp, output, modulePath, version string
}

func run() error {
	var p publication
	flag.StringVar(&p.repository, "repository", "", "Git source repository")
	flag.StringVar(&p.tree, "tree", "", "Git tree ID of the frozen module directory")
	flag.StringVar(&p.timestamp, "time", "", "RFC3339 publication time of the module version")
	flag.StringVar(&p.output, "output", "", "file proxy directory")
	flag.StringVar(&p.modulePath, "module", "", "module path")
	flag.StringVar(&p.version, "version", "", "immutable candidate version")
	flag.Parse()
	if p.repository == "" || p.tree == "" || p.timestamp == "" || p.output == "" || p.modulePath == "" || p.version == "" {
		return errors.New("module proxy: repository, tree, time, output, module and version are required")
	}
	if err := module.Check(p.modulePath, p.version); err != nil {
		return err
	}
	escaped, err := module.EscapePath(p.modulePath)
	if err != nil {
		return err
	}
	directory := filepath.Join(p.output, escaped, "@v")
	if err := os.MkdirAll(directory, publishedDirectoryMode); err != nil {
		return err
	}
	if err := p.publishArtifacts(directory); err != nil {
		return err
	}
	return writeVersionList(directory)
}

func (p publication) publishArtifacts(directory string) error {
	escapedVersion, err := module.EscapeVersion(p.version)
	if err != nil {
		return err
	}
	info, err := versionInfo(p.version, p.timestamp)
	if err != nil {
		return err
	}
	var archive bytes.Buffer
	if err := archiveModule(&archive, module.Version{Path: p.modulePath, Version: p.version}, p.repository, p.tree); err != nil {
		return err
	}
	command := exec.Command(gitExecutable, "-C", p.repository, "show", p.tree+":"+goModFile)
	mod, err := command.Output()
	if err != nil {
		return fmt.Errorf("module proxy: read frozen manifest: %w", err)
	}
	for _, artifact := range []struct {
		suffix string
		data   []byte
	}{{".zip", archive.Bytes()}, {".mod", mod}, {versionInfoSuffix, info}} {
		if err := publishImmutable(filepath.Join(directory, escapedVersion+artifact.suffix), artifact.data); err != nil {
			return err
		}
	}
	return nil
}

func writeVersionList(directory string) (err error) {
	// An older directory scan must not outlast and replace a newer list.
	lock, err := os.OpenFile(filepath.Join(directory, ".list.lock"), os.O_CREATE|os.O_RDWR, publishedFileMode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	release, err := acquireVersionListLock(lock)
	if err != nil {
		return fmt.Errorf("module proxy: lock version list: %w", err)
	}
	defer func() { err = errors.Join(err, release()) }()

	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	var versions []string
	for _, entry := range entries {
		escaped, found := strings.CutSuffix(entry.Name(), versionInfoSuffix)
		if !found || entry.IsDir() {
			continue
		}
		version, err := module.UnescapeVersion(escaped)
		if err != nil {
			return fmt.Errorf("module proxy: decode published version %q: %w", entry.Name(), err)
		}
		if module.CanonicalVersion(version) != version {
			return fmt.Errorf("module proxy: published version %q is not canonical", version)
		}
		if !module.IsPseudoVersion(version) {
			versions = append(versions, version)
		}
	}
	slices.Sort(versions)
	list := strings.Join(versions, "\n")
	if list != "" {
		list += "\n"
	}
	return publishStagedFile(filepath.Join(directory, "list"), []byte(list), os.Rename)
}

func archiveModule(writer io.Writer, version module.Version, repository, tree string) error {
	if len(tree) != 40 || strings.Trim(tree, "0123456789abcdef") != "" {
		return errors.New("module proxy: expected a full Git tree ID")
	}
	kind, err := exec.Command(gitExecutable, "-C", repository, "cat-file", "-t", tree).Output()
	if err != nil {
		return fmt.Errorf("module proxy: resolve module tree: %w", err)
	}
	if strings.TrimSpace(string(kind)) != "tree" {
		return errors.New("module proxy: pin must name a module directory tree")
	}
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

// Field names are fixed by the GOPROXY protocol's $version.info document.
type proxyVersionInfo struct {
	Version string `json:"Version"`
	Time    string `json:"Time"`
}

func versionInfo(version, timestamp string) ([]byte, error) {
	if _, err := time.Parse(time.RFC3339, timestamp); err != nil {
		return nil, fmt.Errorf("module proxy: invalid source timestamp: %w", err)
	}
	info, err := json.Marshal(proxyVersionInfo{Version: version, Time: timestamp})
	return append(info, '\n'), err
}

func publishImmutable(name string, data []byte) error {
	return publishStagedFile(name, data, func(staged, destination string) error {
		if err := os.Link(staged, destination); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrExist) {
			return err
		}
		original, err := os.ReadFile(destination)
		if err != nil {
			return err
		}
		if !bytes.Equal(original, data) {
			return fmt.Errorf("module proxy: immutable artifact differs: %s", destination)
		}
		return nil
	})
}

func publishStagedFile(destination string, data []byte, install func(staged, destination string) error) error {
	staged, err := os.CreateTemp(filepath.Dir(destination), ".module-*")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	if _, err := staged.Write(data); err != nil {
		return errors.Join(err, staged.Close())
	}
	if err := staged.Chmod(publishedFileMode); err != nil {
		return errors.Join(err, staged.Close())
	}
	if err := staged.Close(); err != nil {
		return err
	}
	return install(staged.Name(), destination)
}
