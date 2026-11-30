package sideload

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
	"github.com/spf13/pathologize"
)

const (
	commandNamespace          = "io.github.tangerg.flame.cli"
	maxManifestBytes          = 1 << 20
	defaultCommandTimeout     = 10 * time.Second
	maxCommandTimeout         = 60 * time.Second
	processWaitDelay          = 250 * time.Millisecond
	maxPluginDirectoryEntries = 1024
	maxManifestCommands       = 128
	maxCommandAliases         = 16
	maxCommandNameBytes       = 64
	maxCommandTitleBytes      = 256
)

type DirectorySource struct {
	directories []string
}

func New(directories []string) DirectorySource {
	return DirectorySource{directories: slices.Clone(directories)}
}

func (DirectorySource) ID() string { return "sideload" }

func (d DirectorySource) Discover(ctx context.Context) (extensions.SourceResult, error) {
	discovery := directoryDiscovery{
		scannedRoots: make(map[string]struct{}, len(d.directories)),
		seenPlugins:  make(map[string]struct{}),
	}
	for _, configured := range d.directories {
		if err := context.Cause(ctx); err != nil {
			return extensions.SourceResult{}, err
		}
		discovery.scanRoot(configured)
	}
	return discovery.sourceResult, nil
}

type directoryDiscovery struct {
	sourceResult extensions.SourceResult
	scannedRoots map[string]struct{}
	seenPlugins  map[string]struct{}
}

func (d *directoryDiscovery) scanRoot(configured string) {
	root, err := canonicalDirectory(configured)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		d.sourceResult.Issues = append(d.sourceResult.Issues, fmt.Errorf("resolve plugin directory %q: %w", configured, err))
		return
	}
	rootKey := pathKey(root)
	if _, scanned := d.scannedRoots[rootKey]; scanned {
		return
	}
	d.scannedRoots[rootKey] = struct{}{}
	entries, err := readDirectoryEntries(root)
	if err != nil {
		d.sourceResult.Issues = append(d.sourceResult.Issues, err)
		return
	}
	d.discover(root)
	for _, entry := range entries {
		d.discoverChild(root, entry)
	}
}

func readDirectoryEntries(root string) (_ []os.DirEntry, err error) {
	directory, _, err := filesystem.OpenDirectory(root)
	if err != nil {
		return nil, fmt.Errorf("open plugin directory %q: %w", root, err)
	}
	defer func() {
		if closeErr := directory.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close plugin directory %q: %w", root, closeErr))
		}
	}()
	entries, err := directory.ReadDir(maxPluginDirectoryEntries + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("read plugin directory %q: %w", root, err)
	}
	if len(entries) > maxPluginDirectoryEntries {
		return nil, fmt.Errorf("plugin directory %q has more than %d entries", root, maxPluginDirectoryEntries)
	}
	slices.SortFunc(entries, func(left, right os.DirEntry) int {
		return strings.Compare(left.Name(), right.Name())
	})
	return entries, nil
}

func (d *directoryDiscovery) discoverChild(root string, entry os.DirEntry) {
	if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
		return
	}
	path := filepath.Join(root, entry.Name())
	directory, err := canonicalDirectory(path)
	if err != nil {
		d.sourceResult.Issues = append(d.sourceResult.Issues, fmt.Errorf("resolve plugin directory %q: %w", path, err))
		return
	}
	d.discover(directory)
}

func (d *directoryDiscovery) discover(directory string) {
	discoverDirectory(&d.sourceResult, d.seenPlugins, directory)
}

func discoverDirectory(result *extensions.SourceResult, seen map[string]struct{}, directory string) {
	key := pathKey(directory)
	if _, duplicate := seen[key]; duplicate {
		return
	}
	seen[key] = struct{}{}
	plugin, ok, err := readPlugin(directory)
	if err != nil {
		result.Issues = append(result.Issues, err)
		return
	}
	if ok {
		result.Plugins = append(result.Plugins, plugin)
	}
}

func canonicalDirectory(path string) (string, error) {
	root := ""
	if !filepath.IsAbs(path) {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	canonical, err := filesystem.ResolvePath(root, path)
	if err != nil {
		return "", err
	}
	return (filesystem.DirectoryResolver{}).ResolveExistingDir(canonical)
}

func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

type commandDeclaration struct {
	Protocol int               `json:"protocol"`
	Requires []string          `json:"requires"`
	Entry    string            `json:"entry"`
	Commands []commandManifest `json:"commands"`
}

type commandManifest struct {
	Name      string                    `json:"name"`
	Title     string                    `json:"title"`
	Aliases   []string                  `json:"aliases"`
	Arguments string                    `json:"arguments"`
	Timeout   commandTimeoutDeclaration `json:"timeoutSeconds,omitzero"`
}

type commandTimeoutDeclaration struct {
	present bool
	seconds int
}

func (d commandTimeoutDeclaration) IsZero() bool { return !d.present }

func (d commandTimeoutDeclaration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.seconds)
}

func (d *commandTimeoutDeclaration) UnmarshalJSON(encoded []byte) error {
	if string(encoded) == "null" {
		return errors.New("plugin command timeout must be an integer")
	}
	var seconds int
	if err := json.Unmarshal(encoded, &seconds); err != nil {
		return fmt.Errorf("plugin command timeout: %w", err)
	}
	d.present, d.seconds = true, seconds
	return nil
}

func (d commandTimeoutDeclaration) resolve(name string) (time.Duration, error) {
	if !d.present {
		if d.seconds != 0 {
			return 0, fmt.Errorf("command %q absent timeout carries seconds", name)
		}
		return defaultCommandTimeout, nil
	}
	if d.seconds <= 0 || d.seconds > int(maxCommandTimeout/time.Second) {
		return 0, fmt.Errorf("command %q timeout must be between 1 and %.0f seconds", name, maxCommandTimeout.Seconds())
	}
	return time.Duration(d.seconds) * time.Second, nil
}

func readPlugin(directory string) (extensions.Plugin, bool, error) {
	path := filepath.Join(directory, packagefile.ManifestName)
	source, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return extensions.Plugin{}, false, nil
	}
	if err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("inspect plugin manifest %q: %w", path, err)
	}
	if err := validateManifestSource(path, source); err != nil {
		return extensions.Plugin{}, false, err
	}
	file, info, err := filesystem.OpenFileExpected(path, source, maxManifestBytes)
	if err != nil {
		switch {
		case errors.Is(err, filesystem.ErrChanged):
			return extensions.Plugin{}, false, fmt.Errorf("plugin manifest %q changed while it was being opened", path)
		case errors.Is(err, filesystem.ErrNotRegular):
			return extensions.Plugin{}, false, fmt.Errorf("plugin manifest %q is not a regular file", path)
		case errors.Is(err, filesystem.ErrFileTooLarge):
			return extensions.Plugin{}, false, fmt.Errorf("plugin manifest %q exceeds %d bytes", path, maxManifestBytes)
		default:
			return extensions.Plugin{}, false, fmt.Errorf("open plugin manifest %q: %w", path, err)
		}
	}
	defer func() { _ = file.Close() }()
	if err := validateManifestSource(path, info); err != nil {
		return extensions.Plugin{}, false, err
	}
	encoded, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("read plugin manifest %q: %w", path, err)
	}
	if len(encoded) > maxManifestBytes {
		return extensions.Plugin{}, false, fmt.Errorf("plugin manifest %q exceeds %d bytes", path, maxManifestBytes)
	}
	if err := filesystem.VerifyPathVersion(file, info, path); err != nil {
		if errors.Is(err, filesystem.ErrChanged) {
			return extensions.Plugin{}, false, fmt.Errorf("plugin manifest %q changed while it was being read", path)
		}
		return extensions.Plugin{}, false, fmt.Errorf("verify plugin manifest %q after reading: %w", path, err)
	}
	manifest, err := packagefile.ParseManifest(encoded)
	if err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("decode plugin manifest %q: %w", path, err)
	}
	var namespaces map[string]jsontext.Value
	if len(manifest.Extensions) != 0 {
		if err := json.Unmarshal(manifest.Extensions, &namespaces); err != nil || namespaces == nil {
			return extensions.Plugin{}, false, fmt.Errorf("plugin manifest %q extensions must be an object", path)
		}
	}
	raw, found := namespaces[commandNamespace]
	if !found {
		return extensions.Plugin{}, false, nil
	}
	var declared commandDeclaration
	if err := json.Unmarshal(raw, &declared, json.RejectUnknownMembers(true)); err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("decode CLI extension in %q: %w", path, err)
	}
	plugin, err := compilePlugin(directory, path, manifest, declared)
	if err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("validate CLI extension in %q: %w", path, err)
	}
	return plugin, true, nil
}

func validateManifestSource(path string, info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("plugin manifest %q is not a regular file", path)
	}
	if info.Size() > maxManifestBytes {
		return fmt.Errorf("plugin manifest %q exceeds %d bytes", path, maxManifestBytes)
	}
	return nil
}

func compilePlugin(directory, manifestPath string, manifest packagefile.Manifest, declared commandDeclaration) (extensions.Plugin, error) {
	if declared.Protocol != commandProtocolVersion {
		return extensions.Plugin{}, fmt.Errorf("CLI command protocol %d, want %d", declared.Protocol, commandProtocolVersion)
	}
	if len(declared.Commands) == 0 {
		return extensions.Plugin{}, errors.New("commands must contain at least one command")
	}
	executable, workingDirectory, err := resolveEntry(directory, declared.Entry)
	if err != nil {
		return extensions.Plugin{}, err
	}
	commands, err := compileCommands(manifest.Name, executable, workingDirectory, declared.Commands)
	if err != nil {
		return extensions.Plugin{}, err
	}
	return extensions.Plugin{
		ID: manifest.Name, Version: manifest.Version, Source: manifestPath,
		Requires: declared.Requires, Setup: contributeCommands(commands),
	}, nil
}

func contributeCommands(commands []extensions.SlashCommand) func(*extensions.Scope) error {
	return func(scope *extensions.Scope) error {
		for _, command := range commands {
			if err := scope.ContributeCommand(command); err != nil {
				return err
			}
		}
		return nil
	}
}

func resolveEntry(directory, entry string) (executableSource, string, error) {
	entry, expected, err := validateEntryPath(directory, entry)
	if err != nil {
		return executableSource{}, "", err
	}
	realDirectory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return executableSource{}, "", fmt.Errorf("resolve plugin directory: %w", err)
	}
	realExecutable, err := filepath.EvalSymlinks(expected)
	if err != nil {
		return executableSource{}, "", fmt.Errorf("resolve entry %q: %w", entry, err)
	}
	relative, err := filepath.Rel(realDirectory, realExecutable)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return executableSource{}, "", fmt.Errorf("entry %q escapes its plugin directory", entry)
	}
	source, err := captureExecutable(realDirectory, relative)
	if err != nil {
		return executableSource{}, "", err
	}
	return source, realDirectory, nil
}

func validateEntryPath(directory, entry string) (string, string, error) {
	entry = strings.TrimSpace(entry)
	if entry == "" || filepath.IsAbs(entry) || strings.Contains(entry, `\`) {
		return "", "", fmt.Errorf("entry %q must be a relative slash-separated path", entry)
	}
	expected := filepath.Clean(filepath.Join(directory, filepath.FromSlash(entry)))
	safe := filepath.Clean(pathologize.Join(directory, entry))
	if safe != expected {
		return "", "", fmt.Errorf("entry %q contains unsafe path segments", entry)
	}
	return entry, expected, nil
}

func validateExecutable(entry string, info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("entry %q is not a regular file", entry)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&filesystem.ExecutableBits == 0 {
		return fmt.Errorf("entry %q is not executable", entry)
	}
	return nil
}

func compileCommands(
	pluginID string,
	executable executableSource,
	directory string,
	manifests []commandManifest,
) ([]extensions.SlashCommand, error) {
	if len(manifests) > maxManifestCommands {
		return nil, fmt.Errorf("commands exceeds %d entries", maxManifestCommands)
	}
	seen := make(map[string]struct{}, len(manifests))
	commands := make([]extensions.SlashCommand, 0, len(manifests))
	for _, declared := range manifests {
		command, err := compileCommand(pluginID, executable, directory, declared, seen)
		if err != nil {
			return nil, err
		}
		commands = append(commands, command)
	}
	return commands, nil
}

func compileCommand(
	pluginID string,
	executable executableSource,
	directory string,
	declared commandManifest,
	seen map[string]struct{},
) (extensions.SlashCommand, error) {
	name := strings.TrimSpace(declared.Name)
	if !validCommandSpelling(name) {
		return extensions.SlashCommand{}, fmt.Errorf("command name %q is invalid", declared.Name)
	}
	if err := claimCommandSpelling(seen, name, fmt.Sprintf("command %q is declared more than once", name)); err != nil {
		return extensions.SlashCommand{}, err
	}
	title, err := commandTitle(name, declared.Title)
	if err != nil {
		return extensions.SlashCommand{}, err
	}
	aliases, err := compileAliases(name, declared.Aliases, seen)
	if err != nil {
		return extensions.SlashCommand{}, err
	}
	arguments, err := commandArgumentMode(name, declared.Arguments)
	if err != nil {
		return extensions.SlashCommand{}, err
	}
	timeout, err := declared.Timeout.resolve(name)
	if err != nil {
		return extensions.SlashCommand{}, err
	}
	commandExecutor := executableCommand{
		pluginID: pluginID, command: name, source: executable,
		directory: directory, timeout: timeout,
	}
	return extensions.SlashCommand{
		Descriptor: extensions.CommandDescriptor{
			Name: name, Title: title, Aliases: aliases, Arguments: arguments,
		},
		Execute: commandExecutor.Execute,
	}, nil
}

const declaredNoArguments = "none"

func commandArgumentMode(name, declared string) (extensions.ArgumentMode, error) {
	value := strings.TrimSpace(declared)
	if value == "" || value == declaredNoArguments {
		return extensions.NoArguments, nil
	}
	mode := extensions.ArgumentMode(value)
	if err := mode.Validate(); err != nil {
		return "", fmt.Errorf("command %q has invalid arguments mode %q: %w", name, declared, err)
	}
	return mode, nil
}

func validCommandSpelling(value string) bool {
	return value != "" && len(value) <= maxCommandNameBytes && !strings.ContainsAny(value, " /\t\n")
}

func claimCommandSpelling(seen map[string]struct{}, spelling, message string) error {
	if _, duplicate := seen[spelling]; duplicate {
		return errors.New(message)
	}
	seen[spelling] = struct{}{}
	return nil
}

func commandTitle(name, declared string) (string, error) {
	title := strings.TrimSpace(declared)
	if title == "" {
		return "", fmt.Errorf("command %q has no title", name)
	}
	if len(title) > maxCommandTitleBytes {
		return "", fmt.Errorf("command %q title exceeds %d bytes", name, maxCommandTitleBytes)
	}
	return title, nil
}

func compileAliases(name string, declared []string, seen map[string]struct{}) ([]string, error) {
	if len(declared) > maxCommandAliases {
		return nil, fmt.Errorf("command %q exceeds %d aliases", name, maxCommandAliases)
	}
	aliases := slices.Clone(declared)
	for i, alias := range aliases {
		alias = strings.TrimSpace(alias)
		if !validCommandSpelling(alias) {
			return nil, fmt.Errorf("command %q alias %q is invalid", name, declared[i])
		}
		if err := claimCommandSpelling(seen, alias, fmt.Sprintf("command spelling %q is declared more than once", alias)); err != nil {
			return nil, err
		}
		aliases[i] = alias
	}
	return aliases, nil
}

var _ extensions.Source = DirectorySource{}
