package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/mattn/go-shellwords"
)

type draftEditor struct {
	name string
	args []string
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
	return &draftEditor{name: command[0], args: command[1:]}, nil
}

func (d *draftEditor) command(ctx context.Context, workspace, path string) *exec.Cmd {
	command := exec.CommandContext(ctx, d.name, d.args...) //nolint:gosec // The user explicitly configures their editor command.
	command.Args = append(command.Args, path)
	command.Dir = workspace
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	return command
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
	content, err := localfile.Read(ctx, path, authoring.MaxMessageTextBytes)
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
	path, err := writeEditorDraft(message.Text)
	if err != nil {
		return fmt.Errorf("could not hand the draft to %s: %w", c.editor.name, localfile.Unusable(err))
	}
	workspace := authoringDirectory(c.localDirectory, c.session.Workspace.Path)
	command := c.editor.command(c.ctx, workspace, path)
	err = c.terminal.Hand(command.Run)
	if err != nil {
		if missing, ok := errors.AsType[*exec.Error](err); ok {
			err = missing.Err
		}
		err = fmt.Errorf("could not edit the draft in %s: %w", c.editor.name, localfile.Unusable(err))
		if command.Process == nil {
			return errors.Join(err, removeEditorDraft(path))
		}
	}

	// Even an unsuccessful editor may have saved the only copy of an edit.
	edited, readErr := readEditedDraft(c.ctx, path)
	if readErr != nil {
		failure := fmt.Errorf("could not take the draft back from %s: %w", c.editor.name, readErr)
		if !errors.Is(readErr, os.ErrNotExist) {
			failure = fmt.Errorf("%w. It is still in %s", failure, path)
		}
		return errors.Join(err, failure)
	}
	if err == nil {
		c.replaceDraft(message.WithText(edited))
		_, err = c.saveCurrentDraft()
	}
	if err != nil && edited != message.Text {
		return fmt.Errorf("%w. It is still in %s", err, path)
	}
	if err := errors.Join(err, removeEditorDraft(path)); err != nil {
		return err
	}
	c.notices.tell("updated prompt from external editor")
	return nil
}
