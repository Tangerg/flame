package toolset

import (
	"slices"

	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

func mutationPaths(tool toolcontract.Tool, invocation toolcontract.Invocation) ([]string, error) {
	reporter, ok := toolcontract.As[fs.MutationPathReporter](tool)
	if !ok {
		return nil, nil
	}
	paths, err := reporter.MutationPaths([]byte(invocation.Arguments()))
	if err != nil {
		return nil, err
	}
	return cleanPathList(paths), nil
}

func readPath(invocation toolcontract.Invocation) ([]string, error) {
	request, err := decodeToolArguments[fs.ReadRequest](invocation)
	if err != nil {
		return nil, err
	}
	return []string{request.Path}, nil
}

func cleanPathList(paths []string) []string {
	paths = slices.DeleteFunc(paths, func(path string) bool { return path == "" })
	slices.Sort(paths)
	return slices.Compact(paths)
}
