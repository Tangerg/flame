package dictation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/capture"
	"github.com/Tangerg/flame/sdk/go/procgroup"
)

const (
	HelperArgument  = "--internal-dictation"
	commandVariable = "FLAME_VOICE_COMMAND"
	recordingLimit  = 2 * time.Minute
	finishLimit     = 15 * time.Second
)

// The workspace may supply .flame.yaml. Only the launching user's environment
// may select executable code that will have access to the microphone.
func Record(parent context.Context, finish <-chan struct{}, progress func(string)) (string, error) {
	ctx, cancel := context.WithTimeout(parent, recordingLimit)
	defer cancel()
	path := os.Getenv(commandVariable)
	native := path == ""
	var args []string
	if native {
		if !nativeAvailable {
			return "", errors.New("set " + commandVariable + " to an absolute path to a dictation program")
		}
		var err error
		path, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("locate dictation helper: %w", err)
		}
		args = []string{HelperArgument}
	} else if !filepath.IsAbs(path) {
		return "", errors.New(commandVariable + " must be an absolute executable path")
	}

	// #nosec G204 -- only this executable or an explicit absolute user command, without a shell.
	cmd := exec.CommandContext(ctx, path, args...)
	procgroup.Prepare(cmd)
	cmd.Cancel = func() error { return procgroup.Stop(cmd) }
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = filepath.Dir(path)
	cmd.Env = []string{}
	for _, key := range []string{"HOME", "PATH", "LANG", "LC_ALL", "LC_CTYPE", "TMPDIR", "TMP", "TEMP", "SystemRoot", "USERPROFILE", "XDG_RUNTIME_DIR", "PULSE_SERVER", "FLAME_VOICE_LOCALE"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	output := capture.NewWriter(authoring.MaxMessageTextBytes)
	updates := recognitionUpdates{result: output, progress: progress}
	cmd.Stdout = output
	if native {
		cmd.Stdout = &updates
	}
	control, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("open dictation control: %w", err)
	}
	defer control.Close()
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start dictation: %w", err)
	}
	if native {
		if _, err := control.Write([]byte{1}); err != nil {
			cancel()
			return "", fmt.Errorf("start local recognition: %w", errors.Join(err, cmd.Wait()))
		}
	} else {
		progress("")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-finish:
		closeErr := control.Close()
		if closeErr != nil && !errors.Is(closeErr, os.ErrClosed) {
			cancel()
			return "", fmt.Errorf("stop recording: %w", errors.Join(closeErr, <-done))
		}
		select {
		case err = <-done:
		case <-time.After(finishLimit):
			cancel()
			<-done
			return "", errors.New("dictation timed out while finishing")
		}
	}
	if cause := context.Cause(ctx); cause != nil {
		return "", fmt.Errorf("dictation stopped: %w", cause)
	}
	if err != nil {
		if updates.failure != "" {
			return "", fmt.Errorf("%s: %w", updates.failure, err)
		}
		return "", fmt.Errorf("dictation failed: %w", err)
	}
	if output.Truncated() {
		return "", errors.New("dictation exceeds the prompt limit")
	}
	value := strings.TrimRight(output.String(), "\r\n")
	if !utf8.ValidString(value) || strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	}) {
		return "", errors.New("dictation did not return plain UTF-8 text")
	}
	if strings.TrimSpace(value) == "" {
		return "", errors.New("no speech detected")
	}
	return value, nil
}

// The native recognizer revises the entire utterance. Only the final line is
// committed, after the child exits successfully. Earlier lines are previews.
type recognitionUpdates struct {
	pending  []byte
	failure  string
	progress func(string)
	result   *capture.Writer
}

func (w *recognitionUpdates) Write(data []byte) (int, error) {
	w.pending = append(w.pending, data...)
	for {
		line, rest, found := bytes.Cut(w.pending, []byte{'\n'})
		if len(line) > authoring.MaxMessageTextBytes {
			return 0, errors.New("dictation exceeds the prompt limit")
		}
		if !found {
			return len(data), nil
		}
		w.pending = rest
		if len(line) == 0 {
			continue
		}
		switch line[0] {
		case '=':
			_, _ = w.result.Write(line[1:])
		case '!':
			w.failure = string(line[1:])
		case '+':
			w.progress(string(line[1:]))
		default:
			return 0, errors.New("unexpected response from local recognizer")
		}
	}
}
