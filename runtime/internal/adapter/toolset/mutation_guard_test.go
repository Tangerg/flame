package toolset

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/identity"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/fs"
)

// Swap in a different inode for the actual read and restore the original
// before the caller can observe the path again.
type replacingReader struct {
	dir      string
	executor *fs.LocalExecutor
}

func (r replacingReader) Read(ctx context.Context, input fs.ReadInput) (fs.ReadOutput, error) {
	target := filepath.Join(r.dir, input.Path)
	original := filepath.Join(r.dir, "original")
	substitute := filepath.Join(r.dir, "substitute")
	if err := os.Rename(target, original); err != nil {
		return fs.ReadOutput{}, err
	}
	if err := os.Rename(substitute, target); err != nil {
		return fs.ReadOutput{}, err
	}
	result, err := r.executor.Read(ctx, input)
	if err != nil {
		return fs.ReadOutput{}, err
	}
	if err := os.Rename(target, substitute); err != nil {
		return fs.ReadOutput{}, err
	}
	if err := os.Rename(original, target); err != nil {
		return fs.ReadOutput{}, err
	}
	return result, nil
}

func TestRestoringAPathDoesNotAuthorizeEditingAnUnreadFile(t *testing.T) {
	dir := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(dir, "notes")
	check(os.WriteFile(target, []byte("first\nA\n"), 0o600))
	check(os.WriteFile(filepath.Join(dir, "substitute"), []byte("first\nB\n"), 0o600))
	directory, err := directoryid.Bind(dir)
	check(err)
	root, executor, closeFiles, err := openFilesystem(directory)
	check(err)
	t.Cleanup(func() { check(closeFiles()) })
	access := newFileAccess()
	session, err := identity.NewSession("local")
	check(err)
	ctx := executionctx.WithSessionScope(t.Context(), session, directory)
	invoke := func(op toolcontract.Tool, name, args string) error {
		t.Helper()
		bound, err := toolcontract.Bind(op)
		check(err)
		call, err := bound.Contract().Prepare(toolcontract.Request{Name: name, Arguments: args}, toolcontract.Admission{})
		check(err)
		_, err = bound.Call(ctx, call)
		return err
	}
	read, err := newRuntimeReadTool(trackedReader{root: root, access: access, next: replacingReader{dir, executor}})
	check(err)
	err = invoke(read, "read", `{"path":"notes","max_lines":1}`)
	if _, definite := toolcontract.ClassifyFailure(err); !definite {
		t.Errorf("inconsistent read returned %v", err)
	}
	edit, err := fs.NewEditTool(executor)
	check(err)
	guarded, err := (fileMutations{root: root, access: access, executor: executor}).tool(edit, editCopy)
	check(err)
	err = invoke(guarded, "edit", `{"path":"notes","old_string":"first","new_string":"changed"}`)
	if refusal, ok := toolcontract.ClassifyFailure(err); !ok || refusal.Kind() != toolcontract.FailureKindRejected {
		t.Errorf("edit after inconsistent read returned %v", err)
	}
	content, err := os.ReadFile(target)
	check(err)
	if string(content) != "first\nA\n" {
		t.Fatalf("unread file changed to %q", content)
	}
}
