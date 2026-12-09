package maintenance

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"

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
	b.WriteString("These shells from the summarized conversation still hold their output:")
	for _, sh := range snap.Shells {
		fmt.Fprintf(&b, "\n- %s: %s", sh.ID, sh.Command)
	}
	b.WriteString("\n\nRead output with read_shell_output, stop a running shell with stop_shell, and release a finished one with release_shell.")
	return chat.NewSystemMessage(executionadapter.FrameRuntimeContext(executionadapter.RuntimeContextRetainedShells, strings.TrimSuffix(b.String(), "\n"))), true
}
