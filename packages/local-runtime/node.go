package localruntime

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	jsonv1 "encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const executableBits = 0o111

//go:embed node-release.json
var nodeReleaseJSON []byte

type Node struct {
	command      string
	distribution string
	identity     string
	expected     string
	arguments    []string
}

type nodeRelease struct {
	Version   string   `json:"version"`
	Arguments []string `json:"arguments"`
	Targets   map[string]struct {
		Archive          string `json:"archive"`
		ArchiveSHA256    string `json:"archiveSha256"`
		Executable       string `json:"executable"`
		ExecutableSHA256 string `json:"executableSha256"`
	} `json:"targets"`
}

func nodeSelection() (nodeRelease, error) {
	var release nodeRelease
	if err := jsonv1.Unmarshal(nodeReleaseJSON, &release); err != nil {
		return release, fmt.Errorf("node companion: distribution selection: %w", err)
	}
	return release, nil
}

type NodeTarget struct {
	OS               string
	Arch             string
	Version          string
	ExecutableDigest string
}

func NodeTargets() ([]NodeTarget, error) {
	release, err := nodeSelection()
	if err != nil {
		return nil, err
	}
	targets := make([]NodeTarget, 0, len(release.Targets))
	for target, selection := range release.Targets {
		osName, arch, ok := strings.Cut(target, "-")
		if !ok {
			return nil, errors.New("node companion: invalid distribution target")
		}
		targets = append(targets, NodeTarget{OS: osName, Arch: arch, Version: release.Version, ExecutableDigest: selection.ExecutableSHA256})
	}
	slices.SortFunc(targets, func(a, b NodeTarget) int { return strings.Compare(a.OS+"/"+a.Arch, b.OS+"/"+b.Arch) })
	return targets, nil
}

func (d Distribution) Node() (Node, error) {
	if d.directory == "" {
		return Node{}, errors.New("node companion: runtime distribution is required")
	}
	release, err := nodeSelection()
	if err != nil {
		return Node{}, err
	}
	target, found := release.Targets[runtime.GOOS+"-"+runtime.GOARCH]
	if !found {
		return Node{}, fmt.Errorf("node companion: unsupported distribution target %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	policy := sha256.Sum256([]byte(target.ArchiveSHA256 + "\x00" + strings.Join(release.Arguments, "\x00")))
	return Node{
		distribution: d.directory,
		command:      filepath.Join(d.directory, "runtimes", "node", runtime.GOOS+"-"+runtime.GOARCH, filepath.FromSlash(target.Executable)),
		identity:     "node-" + release.Version + "-" + runtime.GOOS + "-" + runtime.GOARCH + ":" + hex.EncodeToString(policy[:]),
		expected:     target.ExecutableSHA256,
		arguments:    release.Arguments,
	}, nil
}

func (n Node) Command() string                 { return n.command }
func (n Node) ExecutableDigest() string        { return n.expected }
func (n Node) Identity() string                { return n.identity }
func (n Node) Arguments(entry string) []string { return append(slices.Clone(n.arguments), entry) }

// Inspect checks that the executable is present and not redirected. It reads no
// bytes, so it says nothing about their digest.
func (n Node) Inspect() error {
	file, err := n.open()
	if err != nil {
		return err
	}
	return file.Close()
}

func (n Node) open() (_ *os.File, err error) {
	if n.command == "" {
		return nil, errors.New("node companion: distribution selection is required")
	}
	root, err := os.OpenRoot(n.distribution)
	if err != nil {
		return nil, fmt.Errorf("node companion: open distribution: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	relative, err := filepath.Rel(n.distribution, n.command)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, errors.New("node companion: executable is outside distribution")
	}
	selected, err := inspectExecutable(root, relative)
	if err != nil {
		return nil, err
	}
	file, err := root.OpenFile(relative, readOnlyFlags, 0)
	if err != nil {
		return nil, fmt.Errorf("node companion: open executable: %w", err)
	}
	if err := checkOpened(file, selected); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func checkOpened(file *os.File, selected os.FileInfo) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(selected, info) {
		return errors.New("node companion: executable changed while opening")
	}
	if !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode().Perm()&executableBits == 0 {
		return errors.New("node companion: executable must be a regular executable file")
	}
	return nil
}

// Verify compares the bytes of the executable with the selected release.
func (n Node) Verify(ctx context.Context) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := n.open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	digest, err := executableDigest(ctx, file)
	if err != nil {
		return err
	}
	if digest != n.expected {
		return errors.New("node companion: selected executable checksum mismatch")
	}
	return nil
}

func executableDigest(ctx context.Context, file io.Reader) (string, error) {
	hash := sha256.New()
	buffer := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		count, readErr := file.Read(buffer)
		_, _ = hash.Write(buffer[:count])
		if errors.Is(readErr, io.EOF) {
			return hex.EncodeToString(hash.Sum(nil)), nil
		}
		if readErr != nil {
			return "", fmt.Errorf("node companion: read executable: %w", readErr)
		}
	}
}

func inspectExecutable(root *os.Root, relative string) (os.FileInfo, error) {
	var current string
	var selected os.FileInfo
	for segment := range strings.SplitSeq(relative, string(filepath.Separator)) {
		current = filepath.Join(current, segment)
		info, err := root.Lstat(current)
		if err != nil {
			return nil, fmt.Errorf("node companion: inspect executable path: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("node companion: executable path is redirected")
		}
		selected = info
	}
	if !selected.Mode().IsRegular() {
		return nil, errors.New("node companion: executable must be a regular executable file")
	}
	return selected, nil
}
