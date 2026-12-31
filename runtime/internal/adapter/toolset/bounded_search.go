package toolset

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	frame "github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
	"github.com/samber/lo"
)

const (
	maxRuntimeSearchPatternBytes = workspace.MaxGrepQueryBytes
	maxRuntimeGlobPatternBytes   = 4 << 10
	maxRuntimeSearchPathBytes    = 4 << 10
	maxRuntimeSearchResultBytes  = 1 << 20
	runtimeSearchFramingBytes    = 512
)

type runtimeGrepRequest struct {
	Pattern    string `json:"pattern" jsonschema:"minLength=1" jsonschema_description:"Go RE2 regular expression matched against each line, such as func \\w+Handler. Use (?i) for case-insensitive matching."`
	Path       string `json:"path,omitempty" jsonschema_description:"Workspace-relative file or directory to search. Defaults to the workspace root."`
	MaxResults *int   `json:"max_results,omitzero" jsonschema_description:"Stop searching after this many matching lines."`
	ScanAll    bool   `json:"scan_all,omitzero" jsonschema_description:"Keep scanning after max_results lines are found so that total is an exact count. Slower; set it only when you need the count."`
}

type runtimeGlobRequest struct {
	Pattern    string `json:"pattern" jsonschema:"minLength=1" jsonschema_description:"Doublestar glob matched against workspace-relative paths, such as **/*.go or src/**/*.ts."`
	Path       string `json:"path,omitempty" jsonschema_description:"Workspace-relative directory to search under. Defaults to the workspace root."`
	MaxResults *int   `json:"max_results,omitzero" jsonschema_description:"Maximum paths to return. The total includes matches beyond this limit."`
}

func runtimeSearchConstraints(patternBytes int) jsonschema.Constraints {
	// JSON Schema counts Unicode characters. These are necessary scalar bounds;
	// the search owner still enforces the exact UTF-8 byte budgets before I/O.
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"pattern":     {MaxLength: new(uint64(patternBytes))},
		"path":        {MaxLength: new(uint64(maxRuntimeSearchPathBytes))},
		"max_results": {Minimum: new(float64(1)), Maximum: new(float64(workspace.MaxGrepLimit))},
	}}
}

func (runtimeGrepRequest) JSONSchemaConstraints() jsonschema.Constraints {
	return runtimeSearchConstraints(maxRuntimeSearchPatternBytes)
}

func (runtimeGlobRequest) JSONSchemaConstraints() jsonschema.Constraints {
	return runtimeSearchConstraints(maxRuntimeGlobPatternBytes)
}

type runtimeSearchResponse struct {
	Matches   []runtimeSearchResult `json:"matches"`
	Total     int                   `json:"total"`
	Truncated bool                  `json:"truncated"`
	Complete  bool                  `json:"complete"`
	Coverage  runtimeSearchCoverage `json:"coverage"`
}

type runtimeSearchCoverage struct {
	ScannedFiles   int   `json:"scanned_files"`
	SkippedFiles   int   `json:"skipped_files"`
	RemainingPaths int   `json:"remaining_paths"`
	SourceBytes    int64 `json:"source_bytes"`
}

type runtimeSearchResult struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

type runtimePathSearchResponse struct {
	Paths     []string `json:"paths"`
	Total     int      `json:"total"`
	Truncated bool     `json:"truncated"`
	Complete  bool     `json:"complete"`
}

type runtimeSearchTools struct {
	glob toolcontract.Tool
	grep toolcontract.Tool
}

func newRuntimeSearchTools(root session.Workspace, files workspaceadapter.FileBrowser) runtimeSearchTools {
	glob := mustRuntimeSearchFunc(
		toolcontract.FuncConfig{
			Name: string(builtin.Glob), Effect: toolcontract.EffectSafe,
			Description: "Find workspace files whose paths match a glob pattern, sorted by path.\n\n" +
				fmt.Sprintf("Files excluded by .gitignore are skipped. The list stops at max_results paths (default %d), while total still counts every match. ", workspace.DefaultGrepLimit) +
				"Use grep to search file contents and read to open a file.",
		},
		func(ctx context.Context, request runtimeGlobRequest) (runtimePathSearchResponse, error) {
			return runtimeGlob(ctx, files, root, request)
		},
	)
	grep := mustRuntimeSearchFunc(
		toolcontract.FuncConfig{
			Name: string(builtin.Grep), Effect: toolcontract.EffectSafe,
			Description: "Find lines matching a regular expression in workspace files.\n\n" +
				fmt.Sprintf("Each match includes its path and line number. Search skips .gitignore exclusions and stops at max_results matches (default %d). Unless complete is true, total is a lower bound. Check coverage for missed files. ", workspace.DefaultGrepLimit) +
				"Narrow the search with path, use glob to find files by name, and use read to see the lines around a match.",
		},
		func(ctx context.Context, request runtimeGrepRequest) (runtimeSearchResponse, error) {
			return runtimeGrep(ctx, files, root, request)
		},
	)
	return runtimeSearchTools{glob: glob, grep: grep}
}

func mustRuntimeSearchFunc[Input, Output any](
	config toolcontract.FuncConfig,
	call func(context.Context, Input) (Output, error),
) toolcontract.Func[Input, Output] {
	result, err := toolcontract.NewFunc(config, call)
	if err != nil {
		panic(err)
	}
	return result
}

func runtimeGlob(ctx context.Context, files workspaceadapter.FileBrowser, root session.Workspace, request runtimeGlobRequest) (runtimePathSearchResponse, error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return runtimePathSearchResponse{}, cause
	}
	if err := validateRuntimeSearchText(request.Pattern, maxRuntimeGlobPatternBytes, "glob pattern"); err != nil {
		return runtimePathSearchResponse{}, err
	}
	scope, err := runtimeSearchPath(root.Path(), request.Path)
	if err != nil {
		return runtimePathSearchResponse{}, err
	}
	limit := lo.FromPtrOr(request.MaxResults, workspace.DefaultGrepLimit)
	entries, err := files.SearchFiles(ctx, root, scope, request.Pattern)
	if errors.Is(err, path.ErrBadPattern) {
		return runtimePathSearchResponse{}, fmt.Errorf("toolset: invalid glob pattern %q: %w", request.Pattern, err)
	}
	if err != nil {
		return runtimePathSearchResponse{}, fmt.Errorf("toolset: glob workspace: %w", err)
	}

	response := runtimePathSearchResponse{Paths: []string{}, Complete: true}
	material := runtimeSearchFramingBytes
	retain := true
	for _, entry := range entries {
		if entry.Kind != workspace.FileEntryFile {
			continue
		}
		response.Total++
		if !retain {
			continue
		}
		if len(response.Paths) >= limit {
			retain = false
			continue
		}
		encoded, marshalErr := json.Marshal(entry.Path)
		if marshalErr != nil {
			return runtimePathSearchResponse{}, fmt.Errorf("toolset: encode glob path: %w", marshalErr)
		}
		if len(encoded)+1 > maxRuntimeSearchResultBytes-material {
			retain = false
			continue
		}
		response.Paths = append(response.Paths, entry.Path)
		material += len(encoded) + 1
	}
	response.Truncated = response.Total > len(response.Paths)
	return response, nil
}

func grepPattern(expression string) (workspace.LineSearch, error) {
	if regexp.QuoteMeta(expression) == expression {
		return workspace.LiteralSearch(expression, true), nil
	}
	pattern, err := regexp.Compile(expression)
	if err != nil {
		return nil, fmt.Errorf("toolset: invalid grep pattern: %w", err)
	}
	return func(line []byte) (int, int) {
		hit := pattern.FindIndex(line)
		if hit == nil {
			return 0, 0
		}
		start := utf8.RuneCount(line[:hit[0]]) + 1
		return start, start + utf8.RuneCount(line[hit[0]:hit[1]])
	}, nil
}

func runtimeGrep(ctx context.Context, files workspaceadapter.FileBrowser, root session.Workspace, request runtimeGrepRequest) (runtimeSearchResponse, error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return runtimeSearchResponse{}, cause
	}
	if err := validateRuntimeSearchText(request.Pattern, maxRuntimeSearchPatternBytes, "grep pattern"); err != nil {
		return runtimeSearchResponse{}, err
	}
	find, err := grepPattern(request.Pattern)
	if err != nil {
		return runtimeSearchResponse{}, err
	}
	scope, err := runtimeSearchPath(root.Path(), request.Path)
	if err != nil {
		return runtimeSearchResponse{}, err
	}
	limit := lo.FromPtrOr(request.MaxResults, workspace.DefaultGrepLimit)
	result, err := files.Grep(ctx, root, workspace.GrepPlan{
		Path: scope, Find: find, Limit: limit, ScanAll: request.ScanAll,
	})
	if err != nil {
		return runtimeSearchResponse{}, fmt.Errorf("toolset: grep workspace: %w", err)
	}
	response := runtimeSearchResponse{
		Matches:  make([]runtimeSearchResult, 0, len(result.Matches)),
		Total:    result.Total,
		Complete: result.Coverage.Complete(),
		Coverage: runtimeSearchCoverage{ScannedFiles: result.Coverage.ScannedFiles, SkippedFiles: result.Coverage.SkippedFiles,
			RemainingPaths: result.Coverage.RemainingPaths, SourceBytes: result.Coverage.SourceBytes},
	}
	material := runtimeSearchFramingBytes
	for _, match := range result.Matches {
		row := runtimeSearchResult{
			Path: match.Path, Line: match.LineNumber, Text: match.Text,
		}
		encoded, marshalErr := json.Marshal(row)
		if marshalErr != nil {
			return runtimeSearchResponse{}, fmt.Errorf("toolset: encode grep row: %w", marshalErr)
		}
		if len(encoded)+1 > maxRuntimeSearchResultBytes-material {
			break
		}
		response.Matches = append(response.Matches, row)
		material += len(encoded) + 1
	}
	response.Truncated = !response.Complete || response.Total > len(response.Matches)
	return response, nil
}

func validateRuntimeSearchText(value string, limit int, field string) error {
	if value == "" {
		return fmt.Errorf("toolset: %s is required", field)
	}
	if len(value) > limit || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return fmt.Errorf("toolset: invalid %s", field)
	}
	return nil
}

func runtimeSearchPath(root, requested string) (string, error) {
	if len(requested) > maxRuntimeSearchPathBytes || !utf8.ValidString(requested) || strings.ContainsRune(requested, 0) {
		return "", errors.New("toolset: invalid search path")
	}
	if root == "" || !filepath.IsAbs(root) {
		return "", errors.New("toolset: search root must be absolute")
	}
	target, err := filesystem.ResolveInside(root, requested)
	if errors.Is(err, filesystem.ErrOutside) {
		return "", fmt.Errorf("%w: %q", workspace.ErrPathOutsideRoot, requested)
	}
	if err != nil {
		return "", fmt.Errorf("toolset: resolve search path %q: %w", requested, err)
	}
	if _, statErr := os.Stat(target.Path()); errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("toolset: search path %q does not exist", requested)
	} else if statErr != nil {
		return "", fmt.Errorf("toolset: inspect search path %q: %w", requested, statErr)
	}
	if target.Relative == "." {
		return "", nil
	}
	return filepath.ToSlash(target.Relative), nil
}
