package terminal

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalStartsASkillByItsName(t *testing.T) {
	const reply = "the release notes are ready"
	requests := make(chan string, 8)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		requests <- string(body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n",
			`{"id":"chatcmpl_skill","object":"chat.completion.chunk","created":1,"model":"deepseek-chat","choices":[{"index":0,"delta":{"role":"assistant","content":"`+reply+`"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(provider.Close)
	connection, source := openTerminalIntegrationRuntime(t, provider.URL)
	writeSkill := func(name, description string) {
		t.Helper()
		directory := filepath.Join(source.Workspace.Path, ".flame", "skills", name)
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		document := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\nRead the history first.\n", name, description)
		if err := os.WriteFile(filepath.Join(directory, "SKILL.md"), []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const description = "Write the notes of a release"
	writeSkill("release-notes", description)
	writeSkill("export", "Take the name of a command")
	host := openSessionNavigationTerminal(t, connection, source)

	// Enter completes a part of the name, so that the task can follow it.
	host.Type("/release")
	host.Shows(t, description)
	host.Press(input.Enter)
	host.Hides(t, description)
	const message = "/release-notes for 1.4"
	invokeTerminalAction(t, host, "for 1.4")
	host.Shows(t, reply)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for request := ""; !strings.Contains(request, message) || !strings.Contains(request, description); {
		select {
		case request = <-requests:
		case <-ctx.Done():
			t.Fatal("the model never received the skill with its message", context.Cause(ctx))
		}
	}

	host.Type("/export")
	host.Shows(t, "Export a session to Markdown or portable JSON")
	host.Hides(t, "Take the name of a command")
	clearDraft := func() {
		t.Helper()
		if !host.Send(input.Key{Code: input.Character, Rune: 'u', Mods: input.Ctrl}) {
			t.Fatal("could not clear the draft")
		}
	}
	clearDraft()

	const added = "Check the links of the handbook"
	host.Type("/audit")
	host.Shows(t, "/audit")
	writeSkill("audit-links", added)
	host.Shows(t, added)
	clearDraft()

	host.Type("for the next version")
	host.Send(input.Key{Code: input.Character, Rune: 'p', Mods: input.Ctrl})
	host.Shows(t, "search commands")
	host.Type("release-notes")
	host.Shows(t, description)
	host.Press(input.Enter)
	host.Shows(t, "/release-notes for the next version")
}
