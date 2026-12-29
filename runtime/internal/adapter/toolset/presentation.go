package toolset

import (
	json "encoding/json/v2"
	"reflect"

	builtinadapter "github.com/Tangerg/flame/runtime/internal/adapter/toolset/builtin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

type PresentationContract struct {
	ToolName   string
	ResultType reflect.Type
	EnumValues map[reflect.Type][]string
	project    func([]byte) (tool.Result, error)
}

func PresentationContracts() []PresentationContract {
	var contracts []PresentationContract
	for _, name := range builtin.Names() {
		if contract, ok := resultContractFor(name); ok {
			contract.ToolName = string(name)
			contracts = append(contracts, contract)
		}
	}
	return contracts
}

func resultContractFor(name builtin.Name) (PresentationContract, bool) {
	if name == builtin.RunScript {
		return PresentationContract{
			ResultType: reflect.TypeFor[builtin.ScriptResult](),
			EnumValues: map[reflect.Type][]string{
				reflect.TypeFor[builtin.ScriptStatus]():     builtin.ScriptStatus("").JSONSchemaEnum(),
				reflect.TypeFor[builtin.ScriptCallStatus](): builtin.ScriptCallStatus("").JSONSchemaEnum(),
			},
		}, true
	}
	switch name.ResultShape() {
	case extension.ResultShapeCommand:
		return projection(presentCommand), true
	case extension.ResultShapeSearch:
		if name == builtin.Glob {
			return projection(presentPaths), true
		}
		return projection(presentMatches), true
	case extension.ResultShapePatch:
		contract := projection(presentPatch)
		contract.EnumValues = map[reflect.Type][]string{reflect.TypeFor[builtin.ChangeStatus](): builtin.ChangeStatus("").JSONSchemaEnum()}
		return contract, true
	}
	return PresentationContract{}, false
}

func projection[Source, Result any](render func(Source) (Result, error)) PresentationContract {
	return PresentationContract{
		ResultType: reflect.TypeFor[Result](),
		project: func(data []byte) (tool.Result, error) {
			var source Source
			if err := json.Unmarshal(data, &source); err != nil {
				return tool.Result{}, err
			}
			value, err := render(source)
			if err != nil {
				return tool.Result{}, err
			}
			return tool.NewResult(value)
		},
	}
}

// Present preserves text verbatim. Only the producer can declare structured
// output, even when the text itself happens to be a JSON document.
func Present(ref tool.Ref, output toolcontract.Output) (*tool.Result, error) {
	if len(output.Details) == 0 && len(output.Content) == 0 {
		return nil, nil
	}
	result, err := presentResult(ref, output)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func presentResult(ref tool.Ref, output toolcontract.Output) (tool.Result, error) {
	if len(output.Details) != 0 {
		if name, ok := ref.BuiltIn(); ok {
			if contract, ok := resultContractFor(name); ok && contract.project != nil {
				return contract.project(output.Details)
			}
		}
		return tool.ParseResult(output.Details)
	}
	if text, ok := output.Text(); ok {
		return tool.NewResult(text)
	}
	return tool.NewResult(output)
}

func presentCommand(raw builtinadapter.ShellPage) (builtin.CommandResult, error) {
	output, text := raw.Stdout.Text()
	if !text {
		encoded, err := json.Marshal(raw.Stdout)
		if err != nil {
			return builtin.CommandResult{}, err
		}
		output = string(encoded)
	}
	return builtin.CommandResult{Output: output, ExitCode: raw.ExitCode, Page: &builtin.CommandOutputPage{
		ShellID: raw.ShellID, Status: raw.Status, Offset: raw.Offset, NextOffset: raw.NextOffset,
		HasMore: raw.HasMore, Dropped: raw.Dropped, Problem: raw.Problem,
	}}, nil
}

func presentPaths(raw runtimePathSearchResponse) (builtin.SearchResult, error) {
	hits := make([]builtin.SearchHit, len(raw.Paths))
	for i, file := range raw.Paths {
		hits[i] = builtin.SearchHit{Path: file}
	}
	return builtin.SearchResult{Hits: hits, Total: raw.Total, Complete: raw.Complete}, nil
}

func presentMatches(raw runtimeSearchResponse) (builtin.SearchResult, error) {
	hits := make([]builtin.SearchHit, len(raw.Matches))
	for i, match := range raw.Matches {
		hits[i] = builtin.SearchHit{Path: match.Path, Snippet: match.Text, LineNumber: match.Line}
	}
	return builtin.SearchResult{
		Hits: hits, Total: raw.Total, Complete: raw.Complete,
		Coverage: &builtin.SearchCoverage{
			ScannedFiles: raw.Coverage.ScannedFiles, SkippedFiles: raw.Coverage.SkippedFiles,
			RemainingPaths: raw.Coverage.RemainingPaths, SourceBytes: raw.Coverage.SourceBytes,
		},
	}, nil
}

func presentPatch(decoded fs.ApplyPatchResponse) (builtin.PatchResult, error) {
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
	return builtin.PatchResult{Changes: changes}, nil
}
