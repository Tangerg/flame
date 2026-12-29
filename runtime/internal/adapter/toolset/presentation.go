package toolset

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"reflect"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/scope/tools/content"
	"github.com/Tangerg/scope/tools/fs"
)

type PresentationContract struct {
	ToolName   string
	ResultType reflect.Type
	EnumValues map[reflect.Type][]string
}

func PresentationContracts() []PresentationContract {
	var contracts []PresentationContract
	for _, name := range builtin.Names() {
		result, ok := resultContractFor(name)
		if !ok {
			continue
		}
		contract := PresentationContract{ToolName: string(name), ResultType: result.resultType}
		if result.enums != nil {
			contract.EnumValues = result.enums()
		}
		contracts = append(contracts, contract)
	}
	return contracts
}

func Present(ref tool.Ref, result tool.Result) tool.Result {
	name, ok := ref.BuiltIn()
	if !ok {
		return result
	}
	contract, ok := resultContractFor(name)
	if !ok {
		return result
	}
	return contract.project(result)
}

func commandResultContract() resultProjectionContract {
	return resultProjectionContract{project: presentCommandResult, resultType: reflect.TypeFor[builtin.CommandResult]()}
}

type commandExecutionResult struct {
	Stdout     content.Content `json:"stdout"`
	ExitCode   *int            `json:"exit_code"`
	ShellID    string          `json:"shell_id"`
	Status     string          `json:"status"`
	Offset     *int64          `json:"offset"`
	NextOffset int64           `json:"next_offset"`
	HasMore    bool            `json:"has_more_output"`
	Dropped    bool            `json:"output_dropped"`
	Problem    string          `json:"problem"`
}

func presentCommandResult(result tool.Result) tool.Result {
	if _, ok := decodeResult[builtin.CommandResult](result, "output"); ok {
		return result
	}
	raw, ok := decodeResult[commandExecutionResult](result, "stdout", "exit_code")
	if !ok {
		return result
	}
	output, text := raw.Stdout.Text()
	if !text {
		encoded, err := json.Marshal(raw.Stdout)
		if err != nil {
			return result
		}
		output = string(encoded)
	}
	presentation := builtin.CommandResult{Output: output, ExitCode: raw.ExitCode}
	if raw.Offset != nil {
		presentation.Page = &builtin.CommandOutputPage{ShellID: raw.ShellID, Status: raw.Status, Offset: *raw.Offset, NextOffset: raw.NextOffset, HasMore: raw.HasMore, Dropped: raw.Dropped, Problem: raw.Problem}
	}
	return projectResult(result, presentation)
}

func searchResultContract() resultProjectionContract {
	return resultProjectionContract{project: presentSearchResult, resultType: reflect.TypeFor[builtin.SearchResult]()}
}

type localSearchExecutionResult struct {
	Matches   []localSearchMatch     `json:"matches"`
	Files     []string               `json:"files"`
	Paths     []string               `json:"paths"`
	Counts    []localSearchCount     `json:"counts"`
	Total     *int                   `json:"total"`
	Complete  *bool                  `json:"complete"`
	Truncated bool                   `json:"truncated"`
	Coverage  *runtimeSearchCoverage `json:"coverage"`
}

type localSearchMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

type localSearchCount struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

func presentSearchResult(result tool.Result) tool.Result {
	if _, ok := decodeResult[builtin.SearchResult](result, "hits"); ok {
		return result
	}
	raw, ok := decodeResult[localSearchExecutionResult](result, "matches", "files", "paths", "counts")
	if !ok {
		return result
	}
	hits := make([]builtin.SearchHit, 0, len(raw.Matches)+len(raw.Files)+len(raw.Paths)+len(raw.Counts))
	for _, match := range raw.Matches {
		hits = append(hits, builtin.SearchHit{Path: match.Path, Snippet: match.Text, LineNumber: match.Line})
	}
	for _, path := range raw.Files {
		hits = append(hits, builtin.SearchHit{Path: path})
	}
	for _, path := range raw.Paths {
		hits = append(hits, builtin.SearchHit{Path: path})
	}
	for _, count := range raw.Counts {
		hits = append(hits, builtin.SearchHit{Path: count.Path, Snippet: strconv.Itoa(count.Count) + " matches"})
	}
	presentation := builtin.SearchResult{Hits: hits, Total: raw.Total, Complete: raw.Complete, Truncated: raw.Truncated}
	if raw.Coverage != nil {
		presentation.Coverage = &builtin.SearchCoverage{
			ScannedFiles: raw.Coverage.ScannedFiles, SkippedFiles: raw.Coverage.SkippedFiles,
			RemainingPaths: raw.Coverage.RemainingPaths, SourceBytes: raw.Coverage.SourceBytes,
		}
	}
	return projectResult(result, presentation)
}

func patchResultContract() resultProjectionContract {
	return resultProjectionContract{
		project: presentApplyPatchResult, resultType: reflect.TypeFor[builtin.PatchResult](), enums: patchResultEnums,
	}
}

func patchResultEnums() map[reflect.Type][]string {
	return map[reflect.Type][]string{
		reflect.TypeFor[builtin.ChangeStatus](): builtin.ChangeStatus("").JSONSchemaEnum(),
	}
}

func scriptResultContract() resultProjectionContract {
	return resultProjectionContract{
		project:    func(result tool.Result) tool.Result { return result },
		resultType: reflect.TypeFor[builtin.ScriptResult](),
		enums: func() map[reflect.Type][]string {
			return map[reflect.Type][]string{
				reflect.TypeFor[builtin.ScriptStatus]():     builtin.ScriptStatus("").JSONSchemaEnum(),
				reflect.TypeFor[builtin.ScriptCallStatus](): builtin.ScriptCallStatus("").JSONSchemaEnum(),
			}
		},
	}
}

func presentApplyPatchResult(result tool.Result) tool.Result {
	decoded, ok := decodeResult[fs.ApplyPatchResponse](result, "files")
	if !ok || len(decoded.Files) == 0 {
		return result
	}
	changes := make([]builtin.AppliedChange, 0, len(decoded.Files))
	for _, file := range decoded.Files {
		status := builtin.Modified
		switch {
		case file.MovedFrom != "":
			status = builtin.Moved
		case file.Created:
			status = builtin.Added
		case file.Deleted:
			status = builtin.Deleted
		}
		changes = append(changes, builtin.AppliedChange{
			Path: file.Path, Status: status, From: file.MovedFrom, Hunks: file.Hunks,
		})
	}
	return projectResult(result, builtin.PatchResult{Changes: changes})
}

func decodeResult[T any](result tool.Result, knownFields ...string) (T, bool) {
	data, err := json.Marshal(result)
	if err != nil {
		return *new(T), false
	}
	return decodePresentation[T](data, knownFields...)
}

func decodePresentation[T any](data []byte, knownFields ...string) (T, bool) {
	var decoded T
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(data, &fields); err != nil {
		return decoded, false
	}
	for _, field := range knownFields {
		if _, ok := fields[field]; !ok {
			continue
		}
		if json.Unmarshal(data, &decoded) == nil {
			return decoded, true
		}
		return decoded, false
	}
	return decoded, false
}

type presentationValue interface {
	builtin.CommandResult | builtin.SearchResult | builtin.PatchResult
}

func projectResult[T presentationValue](original tool.Result, value T) tool.Result {
	projected, err := tool.NewResult(value)
	if err != nil {
		return original
	}
	return projected
}
