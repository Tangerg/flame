package toolset

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

func (r *Resolver) openDiagnostic(root string, name builtincontract.Name) (_ toolcontract.Tool, _ func() error, err error) {
	authority, executor, release, err := openFilesystem(root)
	if err != nil {
		return nil, nil, fmt.Errorf("toolset: construct direct filesystem executor: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, release())
		}
	}()
	readTool, err := newRuntimeReadTool(executor)
	if err != nil {
		return nil, nil, err
	}
	search, err := newRuntimeSearchTools(root, r.files)
	if err != nil {
		return nil, nil, err
	}
	for _, direct := range []toolcontract.Tool{readTool, search.glob, search.grep} {
		if direct.Definition().Name == string(name) {
			return withWorkspacePath(direct, authority), release, nil
		}
	}
	return nil, nil, fmt.Errorf("toolset: direct tool %q is not registered", name)
}

func normalizeDirectArguments(root string, name builtincontract.Name, invocation toolcontract.Invocation) (string, error) {
	switch name {
	case builtincontract.Read:
		request, err := decodeToolArguments[fs.ReadRequest](invocation)
		if err != nil {
			return "", fmt.Errorf("toolset: decode direct read arguments: %w", err)
		}
		path, err := directPath(root, request.Path)
		if err != nil {
			return "", err
		}
		request.Path = path
		return encodeDirectArguments(request)
	case builtincontract.Glob:
		request, err := decodeToolArguments[runtimeGlobRequest](invocation)
		if err != nil {
			return "", fmt.Errorf("toolset: decode direct glob arguments: %w", err)
		}
		if request.Path != "" {
			path, err := directPath(root, request.Path)
			if err != nil {
				return "", err
			}
			request.Path = path
		}
		return encodeDirectArguments(request)
	case builtincontract.Grep:
		request, err := decodeToolArguments[runtimeGrepRequest](invocation)
		if err != nil {
			return "", fmt.Errorf("toolset: decode direct grep arguments: %w", err)
		}
		if request.Path != "" {
			path, err := directPath(root, request.Path)
			if err != nil {
				return "", err
			}
			request.Path = path
		}
		return encodeDirectArguments(request)
	default:
		return "", fmt.Errorf("toolset: direct tool %q is not registered", name)
	}
}

func decodeToolArguments[T any](invocation toolcontract.Invocation) (T, error) {
	var request T
	err := json.Unmarshal([]byte(invocation.Arguments()), &request, json.RejectUnknownMembers(true))
	return request, err
}

func encodeDirectArguments(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("toolset: encode direct arguments: %w", err)
	}
	return string(encoded), nil
}

func directPath(root, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: path is required", workspaceapp.ErrPathRequired)
	}
	if !filepath.IsAbs(path) {
		if _, err := rootRelative(root, path); err != nil {
			return "", fmt.Errorf("%w: %w", workspaceapp.ErrPathOutsideRoot, err)
		}
	}
	// Resolve both values first. On macOS, temporary directories commonly have
	// a lexical /var/... spelling but a physical /private/var/... spelling;
	// comparing only a resolved target to an unresolved root would reject an
	// in-root file (or make the policy platform-dependent).
	resolvedRoot, err := filesystem.ResolvePath("", root)
	if err != nil {
		return "", fmt.Errorf("%w: resolve root %q: %w", workspaceapp.ErrPathOutsideRoot, root, err)
	}
	resolved, err := filesystem.ResolvePath(resolvedRoot, path)
	if err != nil {
		return "", fmt.Errorf("%w: resolve %q: %w", workspaceapp.ErrPathOutsideRoot, path, err)
	}
	inside, err := filesystem.ContainsPath(resolvedRoot, resolved)
	if err != nil {
		return "", fmt.Errorf("%w: compare %q: %w", workspaceapp.ErrPathOutsideRoot, path, err)
	}
	if !inside {
		return "", fmt.Errorf("%w: %q", workspaceapp.ErrPathOutsideRoot, path)
	}
	relative, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %w", workspaceapp.ErrPathOutsideRoot, path, err)
	}
	return relative, nil
}

func directResult(output toolcontract.Output) (tool.Result, error) {
	if err := output.Validate(); err != nil {
		return tool.Result{}, fmt.Errorf("toolset: invalid direct tool output: %w", err)
	}
	if len(output.Details) > 0 {
		result, err := tool.ParseResult(output.Details)
		if err != nil {
			return tool.Result{}, fmt.Errorf("toolset: decode direct tool details: %w", err)
		}
		return result, nil
	}
	text, textual := output.Text()
	if !textual {
		return tool.Result{}, errors.New("toolset: direct tool returned unsupported media output")
	}
	if result, err := tool.ParseResult([]byte(text)); err == nil {
		return result, nil
	}
	return tool.NewResult(text)
}
