package maintenance

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	executionadapter "github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/scope/core/chat"
)

type RetainedShell struct {
	ID      string
	Command string
}

type LiveStateSnapshot struct {
	Shells []RetainedShell
}

func (l LiveStateSnapshot) empty() bool {
	return len(l.Shells) == 0
}

type LiveStateSnapshotter func(ctx context.Context, sessionID identity.SessionID) LiveStateSnapshot

func liveStateReminder(snap LiveStateSnapshot) (chat.Message, bool) {
	if snap.empty() {
		return chat.Message{}, false
	}
	var b strings.Builder
	b.WriteString("The earlier conversation was summarized to save context. These shell handles retained the original command output at compaction time.\n")
	if len(snap.Shells) > 0 {
		b.WriteString("\nUse read_shell_output with a byte offset, stop_shell to request a stop, and release_shell to release a finished handle.")
		for _, sh := range snap.Shells {
			fmt.Fprintf(&b, "\n  - %s: %s", sh.ID, sh.Command)
		}
		b.WriteByte('\n')
	}
	return chat.NewSystemMessage(executionadapter.FrameRuntimeContext(executionadapter.RuntimeContextRetainedShells, strings.TrimSuffix(b.String(), "\n"))), true
}
