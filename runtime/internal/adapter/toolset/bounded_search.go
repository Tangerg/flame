package toolset

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
	"github.com/samber/lo"
)

const (
	maxRuntimeSearchPatternBytes = workspaceapp.MaxGrepQueryBytes
	maxRuntimeGlobPatternBytes   = 4 << 10
	maxRuntimeSearchPathBytes    = 4 << 10
	maxRuntimeSearchResultBytes  = 1 << 20
	runtimeSearchFramingBytes    = 512
)

type runtimeGrepRequest struct {
	Pattern    string `json:"pattern" jsonschema:"minLength=1" jsonschema_description:"Go RE2 regular expression matched against each line, such as func \\w+Handler. Use (?i) for case-insensitive matching."`
	Path       string `json:"path,omitempty" jsonschema_description:"Workspace-relative file or directory to search. Defaults to the workspace root."`
	MaxResults *int   `json:"max_results,omitzero" jsonschema_description:"Maximum matching lines to return."`
	ScanAll    bool   `json:"scan_all,omitzero" jsonschema_description:"Keep scanning after max_results lines are found so that total is an exact count. Slower; set it only when you need the count."`
}

type runtimeGlobRequest struct {
	Pattern    string `json:"pattern" jsonschema:"minLength=1" jsonschema_description:"Doublestar glob matched against workspace-relative paths, such as **/*.go or src/**/*.ts."`
	Path       string `json:"path,omitempty" jsonschema_description:"Workspace-relative directory to search under. Defaults to the workspace root."`
	MaxResults *int   `json:"max_results,omitzero" jsonschema_description:"Maximum paths to return; total still counts every match."`
}

func runtimeSearchConstraints(patternBytes int) jsonschema.Constraints {
	// JSON Schema counts Unicode characters. These are necessary scalar bounds;
	// the search owner still enforces the exact UTF-8 byte budgets before I/O.
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"pattern":     {MaxLength: new(uint64(patternBytes))},
		"path":        {MaxLength: new(uint64(maxRuntimeSearchPathBytes))},
		"max_results": {Minimum: new(float64(1)), Maximum: new(float64(workspaceapp.MaxGrepLimit))},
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

type concurrentSearchTool struct{ toolcontract.Tool }

func (source concurrentSearchTool) Unwrap() toolcontract.Tool { return source.Tool }

func (concurrentSearchTool) ConcurrencyPolicy() func(toolcontract.Invocation) (string, bool) {
	return func(toolcontract.Invocation) (string, bool) { return "", true }
}

type runtimeSearchTools struct {
	glob toolcontract.Tool
	grep toolcontract.Tool
}

func newRuntimeSearchTools(root string, files workspaceadapter.FileBrowser) runtimeSearchTools {
	glob := mustRuntimeSearchFunc(
		toolcontract.FuncConfig{
			Name: string(builtincontract.Glob), Effect: toolcontract.EffectSafe,
			Description: "Find workspace files whose paths match a glob pattern, sorted by path.\n\n" +
				fmt.Sprintf("Files excluded by .gitignore are skipped. The list stops at max_results paths (default %d), while total still counts every match. ", workspaceapp.DefaultGrepLimit) +
				"Use grep to search file contents and read to open a file.",
		},
		func(ctx context.Context, request runtimeGlobRequest) (runtimePathSearchResponse, error) {
			return runtimeGlob(ctx, files, root, request)
		},
	)
	grep := mustRuntimeSearchFunc(
		toolcontract.FuncConfig{
			Name: string(builtincontract.Grep), Effect: toolcontract.EffectSafe,
			Description: "Search workspace file contents with a regular expression and return matching lines with their paths and line numbers.\n\n" +
				fmt.Sprintf("Files excluded by .gitignore are skipped. The search stops after max_results matching lines (default %d), so total is a lower bound unless complete is true; coverage reports files that were skipped or not read. ", workspaceapp.DefaultGrepLimit) +
				"Narrow the search with path, use glob to find files by name, and use read to see the lines around a match.",
		},
		func(ctx context.Context, request runtimeGrepRequest) (runtimeSearchResponse, error) {
			return runtimeGrep(ctx, files, root, request)
		},
	)
	return runtimeSearchTools{
		glob: concurrentSearchTool{Tool: glob},
		grep: concurrentSearchTool{Tool: grep},
	}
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

func runtimeGlob(ctx context.Context, files workspaceadapter.FileBrowser, root string, request runtimeGlobRequest) (runtimePathSearchResponse, error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return runtimePathSearchResponse{}, cause
	}
	if err := validateRuntimeSearchText(request.Pattern, maxRuntimeGlobPatternBytes, "glob pattern"); err != nil {
		return runtimePathSearchResponse{}, err
	}
	path, err := runtimeSearchPath(root, request.Path)
	if err != nil {
		return runtimePathSearchResponse{}, err
	}
	limit := lo.FromPtrOr(request.MaxResults, workspaceapp.DefaultGrepLimit)
	entries, err := files.SearchFiles(ctx, root, path, request.Pattern)
	if errors.Is(err, pathpkg.ErrBadPattern) {
		return runtimePathSearchResponse{}, searchFailure(fmt.Errorf("toolset: invalid glob pattern %q: %w", request.Pattern, err))
	}
	if err != nil {
		return runtimePathSearchResponse{}, fmt.Errorf("toolset: glob workspace: %w", err)
	}

	response := runtimePathSearchResponse{Paths: []string{}, Complete: true}
	material := runtimeSearchFramingBytes
	retain := true
	for _, entry := range entries {
		if entry.Kind != workspaceapp.FileEntryFile {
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

func runtimeGrep(ctx context.Context, files workspaceadapter.FileBrowser, root string, request runtimeGrepRequest) (runtimeSearchResponse, error) {
	if cause := frame.ContextError(ctx); cause != nil {
		return runtimeSearchResponse{}, cause
	}
	if err := validateRuntimeSearchText(request.Pattern, maxRuntimeSearchPatternBytes, "grep pattern"); err != nil {
		return runtimeSearchResponse{}, err
	}
	pattern, err := regexp.Compile(request.Pattern)
	if err != nil {
		return runtimeSearchResponse{}, searchFailure(fmt.Errorf("toolset: invalid grep pattern: %w", err))
	}
	path, err := runtimeSearchPath(root, request.Path)
	if err != nil {
		return runtimeSearchResponse{}, err
	}
	limit := lo.FromPtrOr(request.MaxResults, workspaceapp.DefaultGrepLimit)
	result, err := files.Grep(ctx, root, workspaceapp.GrepPlan{
		Path: path, Pattern: pattern, Limit: limit, ScanAll: request.ScanAll,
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

// searchFailure reports a request the model can correct. Any other search error
// stays a fault that Scope settles without detail, since it can name host paths.
func searchFailure(cause error) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindFailed, cause)
}

func validateRuntimeSearchText(value string, limit int, field string) error {
	if value == "" {
		return searchFailure(fmt.Errorf("toolset: %s is required", field))
	}
	if len(value) > limit || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return searchFailure(fmt.Errorf("toolset: invalid %s", field))
	}
	return nil
}

func runtimeSearchPath(root, requested string) (string, error) {
	if len(requested) > maxRuntimeSearchPathBytes || !utf8.ValidString(requested) || strings.ContainsRune(requested, 0) {
		return "", searchFailure(errors.New("toolset: invalid search path"))
	}
	if root == "" || !filepath.IsAbs(root) {
		return "", errors.New("toolset: search root must be absolute")
	}
	canonicalRoot, err := filesystem.ResolvePath("", root)
	if err != nil {
		return "", fmt.Errorf("toolset: resolve search root: %w", err)
	}
	if requested == "" {
		return "", nil
	}
	target, err := filesystem.ResolvePath(canonicalRoot, requested)
	if err != nil {
		return "", fmt.Errorf("toolset: resolve search path %q: %w", requested, err)
	}
	inside, err := filesystem.ContainsPath(canonicalRoot, target)
	if err != nil {
		return "", fmt.Errorf("toolset: compare search path %q: %w", requested, err)
	}
	if !inside {
		return "", searchFailure(fmt.Errorf("%w: %q", workspaceapp.ErrPathOutsideRoot, requested))
	}
	if _, statErr := os.Stat(target); errors.Is(statErr, os.ErrNotExist) {
		return "", searchFailure(fmt.Errorf("toolset: search path %q does not exist", requested))
	} else if statErr != nil {
		return "", fmt.Errorf("toolset: inspect search path %q: %w", requested, statErr)
	}
	relative, err := filepath.Rel(canonicalRoot, target)
	if err != nil {
		return "", fmt.Errorf("toolset: relativize search path %q: %w", requested, err)
	}
	if relative == "." {
		return "", nil
	}
	return filepath.ToSlash(relative), nil
}
