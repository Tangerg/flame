package sideload

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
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

type Discovery struct {
	Plugins []extensions.Plugin
	Issues  []error
}

func Discover(ctx context.Context, directories []string) (Discovery, error) {
	scan := directoryDiscovery{
		scannedRoots: make(map[string]struct{}, len(directories)),
		seenPlugins:  make(map[string]struct{}),
	}
	for _, directory := range directories {
		if err := context.Cause(ctx); err != nil {
			return Discovery{}, err
		}
		scan.scanRoot(ctx, directory)
	}
	if err := context.Cause(ctx); err != nil {
		return Discovery{}, err
	}
	return scan.result, nil
}

type directoryDiscovery struct {
	result       Discovery
	scannedRoots map[string]struct{}
	seenPlugins  map[string]struct{}
}

func (d *directoryDiscovery) scanRoot(ctx context.Context, configured string) {
	root, err := canonicalDirectory(configured)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		d.result.Issues = append(d.result.Issues, fmt.Errorf("resolve plugin directory %q: %w", configured, err))
		return
	}
	rootKey := pathKey(root)
	if _, scanned := d.scannedRoots[rootKey]; scanned {
		return
	}
	d.scannedRoots[rootKey] = struct{}{}
	entries, more, err := filesystem.At(root).List(maxPluginDirectoryEntries)
	if err == nil && more {
		err = fmt.Errorf("it has more than %d entries", maxPluginDirectoryEntries)
	}
	if err != nil {
		d.result.Issues = append(d.result.Issues, fmt.Errorf("could not list the plugin folder %s: %w", root, localfile.Unusable(err)))
		return
	}
	d.discover(ctx, root)
	for _, entry := range entries {
		d.discoverChild(ctx, root, entry)
	}
}

func (d *directoryDiscovery) discoverChild(ctx context.Context, root string, entry os.DirEntry) {
	if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
		return
	}
	path := filepath.Join(root, entry.Name())
	directory, err := canonicalDirectory(path)
	if err != nil {
		d.result.Issues = append(d.result.Issues, fmt.Errorf("resolve plugin directory %q: %w", path, err))
		return
	}
	d.discover(ctx, directory)
}

func (d *directoryDiscovery) discover(ctx context.Context, directory string) {
	key := pathKey(directory)
	if _, duplicate := d.seenPlugins[key]; duplicate {
		return
	}
	d.seenPlugins[key] = struct{}{}
	plugin, ok, err := readPlugin(ctx, directory)
	if err != nil {
		d.result.Issues = append(d.result.Issues, err)
		return
	}
	if ok {
		d.result.Plugins = append(d.result.Plugins, plugin)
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
	return filesystem.CanonicalDirectory(canonical)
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
	Name      string         `json:"name"`
	Title     string         `json:"title"`
	Aliases   []string       `json:"aliases"`
	Arguments string         `json:"arguments"`
	Timeout   jsontext.Value `json:"timeoutSeconds,omitzero"`
}

func commandTimeout(name string, value jsontext.Value) (time.Duration, error) {
	if len(value) == 0 {
		return defaultCommandTimeout, nil
	}
	if value.Kind() == 'n' {
		return 0, fmt.Errorf("command %q timeout must be an integer", name)
	}
	var seconds int
	if err := json.Unmarshal(value, &seconds); err != nil {
		return 0, fmt.Errorf("command %q timeout: %w", name, err)
	}
	if seconds <= 0 || seconds > int(maxCommandTimeout/time.Second) {
		return 0, fmt.Errorf("command %q timeout must be between 1 and %.0f seconds", name, maxCommandTimeout.Seconds())
	}
	return time.Duration(seconds) * time.Second, nil
}

func readPlugin(ctx context.Context, directory string) (extensions.Plugin, bool, error) {
	path := filepath.Join(directory, packagefile.ManifestName)
	encoded, err := filesystem.At(path).Read(ctx, maxManifestBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return extensions.Plugin{}, false, nil
	}
	if err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("could not read %s: %w", path, localfile.Unusable(err))
	}
	manifest, err := packagefile.ParseManifest(encoded)
	if err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("decode plugin manifest %q: %w", path, err)
	}
	raw, found := manifest.Extensions[commandNamespace]
	if !found {
		return extensions.Plugin{}, false, nil
	}
	var declared commandDeclaration
	if err := json.Unmarshal(raw, &declared, json.RejectUnknownMembers(true)); err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("decode CLI extension in %q: %w", path, err)
	}
	plugin, err := compilePlugin(ctx, directory, path, manifest, declared)
	if err != nil {
		return extensions.Plugin{}, false, fmt.Errorf("validate CLI extension in %q: %w", path, err)
	}
	return plugin, true, nil
}

func compilePlugin(ctx context.Context, directory, manifestPath string, manifest packagefile.Manifest, declared commandDeclaration) (extensions.Plugin, error) {
	if declared.Protocol != commandProtocolVersion {
		return extensions.Plugin{}, fmt.Errorf("CLI command protocol %d, want %d", declared.Protocol, commandProtocolVersion)
	}
	if len(declared.Commands) == 0 {
		return extensions.Plugin{}, errors.New("commands must contain at least one command")
	}
	executable, workingDirectory, err := resolveEntry(ctx, directory, declared.Entry)
	if err != nil {
		return extensions.Plugin{}, err
	}
	commands, err := compileCommands(manifest.Name, executable, workingDirectory, declared.Commands)
	if err != nil {
		return extensions.Plugin{}, err
	}
	return extensions.Plugin{
		ID: manifest.Name, Version: manifest.Version, Source: manifestPath,
		Requires: declared.Requires, Commands: commands,
	}, nil
}

func resolveEntry(ctx context.Context, directory, entry string) (executableSource, string, error) {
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
	source, err := captureExecutable(ctx, realDirectory, relative)
	if err != nil {
		return executableSource{}, "", err
	}
	return source, realDirectory, nil
}

func validateEntryPath(directory, entry string) (string, string, error) {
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
	arguments, err := commandArguments(name, declared.Arguments)
	if err != nil {
		return extensions.SlashCommand{}, err
	}
	timeout, err := commandTimeout(name, declared.Timeout)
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

func commandArguments(name, declared string) (extensions.Arguments, error) {
	switch strings.TrimSpace(declared) {
	case "", "none":
		return extensions.Arguments{}, nil
	case "optional":
		return extensions.Optional("[argument]"), nil
	case "required":
		return extensions.Required("<argument>"), nil
	default:
		return extensions.Arguments{}, fmt.Errorf("command %q has invalid arguments mode %q", name, declared)
	}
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
