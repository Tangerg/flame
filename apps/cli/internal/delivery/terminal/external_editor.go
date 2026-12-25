package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/mattn/go-shellwords"
)

type draftEditor struct {
	command []string
}

func configuredDraftEditor() (*draftEditor, error) {
	configured := ""
	for _, name := range []string{"FLAME_EDITOR", "VISUAL", "EDITOR"} {
		if configured = strings.TrimSpace(os.Getenv(name)); configured != "" {
			break
		}
	}
	if configured == "" {
		configured = "vi"
	}
	command, err := shellwords.Parse(configured)
	if err != nil {
		return nil, fmt.Errorf("could not read the editor command: %w", err)
	}
	if len(command) == 0 || strings.TrimSpace(command[0]) == "" {
		return nil, errors.New("editor command is empty")
	}
	return &draftEditor{command: command}, nil
}

// Edit leaves its copy behind when it cannot take it back, for the text is
// nowhere else. A copy that cannot be removed does not hold back the text.
func (d *draftEditor) Edit(ctx context.Context, session program.Session, workspace, original string) (string, error) {
	editor := d.command[0]
	path, err := writeEditorDraft(original)
	if err != nil {
		return "", fmt.Errorf("could not hand the draft to %s: %w", editor, localfile.Unusable(err))
	}
	arguments := append(slices.Clone(d.command[1:]), path)
	command := exec.CommandContext(ctx, editor, arguments...) //nolint:gosec // The user explicitly configures their editor command.
	command.Dir = workspace
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := session.Hand(command.Run); err != nil {
		if missing, ok := errors.AsType[*exec.Error](err); ok {
			err = missing.Err
		}
		return "", errors.Join(fmt.Errorf("could not edit the draft in %s: %w", editor, localfile.Unusable(err)), removeEditorDraft(path))
	}
	edited, err := readEditedDraft(ctx, path)
	if err != nil {
		return "", fmt.Errorf("could not take the draft back from %s: %w. It is still in %s", editor, err, path)
	}
	return edited, removeEditorDraft(path)
}

func writeEditorDraft(original string) (_ string, err error) {
	temporary, err := os.CreateTemp("", "flame-prompt-*.md")
	if err != nil {
		return "", err
	}
	path := temporary.Name()
	defer func() {
		if err = errors.Join(err, temporary.Close()); err != nil {
			err = errors.Join(err, removeEditorDraft(path))
		}
	}()
	if err := temporary.Chmod(filesystem.PrivateFileMode); err != nil {
		return "", err
	}
	if _, err := io.WriteString(temporary, original); err != nil {
		return "", err
	}
	return path, temporary.Sync()
}

func removeEditorDraft(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("could not remove the copy of the draft: %w", err)
	}
	return nil
}

func readEditedDraft(ctx context.Context, path string) (string, error) {
	content, err := localfile.Read(ctx, path, workbench.MaxStateRecordBytes)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return "", errors.New("it is not valid UTF-8 text")
	}
	return string(content), nil
}

func (c *promptComposer) editExternally() error {
	if c.busy() {
		return errRunFirst
	}
	message, err := c.message()
	if err != nil {
		return err
	}
	edited, err := c.editor.Edit(c.ctx, c.terminal, authoringDirectory(c.localDirectory, c.session.current.Workspace.Path), message.Text)
	if err != nil && edited == "" {
		return err
	}
	if c.recoverDraft(message.WithText(edited)) == nil && err == nil {
		c.notices.tell("updated prompt from external editor")
	}
	return err
}
