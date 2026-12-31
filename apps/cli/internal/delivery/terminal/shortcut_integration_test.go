package terminal

import (
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestTerminalDraftOpensTheDisplayedApproval(t *testing.T) {
	provider, respond := runtimefixture.PausedInteractiveModel(t)
	connection, session := openTerminalIntegrationRuntime(t, provider)
	host := openSessionNavigationTerminal(t, connection, session)
	if !host.Type("exercise the shell branch") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the shell request")
	}
	host.Shows(t, "working")
	host.Type("draft")
	host.Shows(t, "draft")
	respond()
	host.Shows(t, "tab approval")
	host.Type("2")
	host.Shows(t, "draft2")
	clickDisplayedLabel(t, host, "tab approval")
	host.Shows(t, "● 1. Allow once")
	host.Press(input.Esc)
	host.Shows(t, "tab approval")
	host.Type("!")
	host.Shows(t, "draft2!")
	snapshot, err := connection.GetSession(t.Context(), session.ID)
	if err != nil || len(snapshot.Interrupts) != 1 {
		t.Fatalf("leaving the form resolved the request: %+v, %v", snapshot.Interrupts, err)
	}
}

func TestTerminalReviewShortcutsRestoreTheDisplayedForm(t *testing.T) {
	provider, respond := runtimefixture.PausedInteractiveModel(t)
	connection, session := openTerminalIntegrationRuntime(t, provider)
	host := openSessionNavigationTerminal(t, connection, session)
	if !host.Type("exercise the shell branch") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the shell request")
	}
	host.Shows(t, "working")
	if !host.Press(input.Tab) || !host.Type("v") {
		t.Fatal("terminal refused to open the reader")
	}
	host.Shows(t, "esc close")
	host.Type("/")
	host.Shows(t, "Find in the reader")
	host.Type("shell branch")
	host.Shows(t, "1/1")
	respond()
	clickDisplayedLabel(t, host, "tab approval")
	host.Shows(t, "Run contract checks")
	host.Type("3")
	host.Press(input.Tab)
	host.Type("read only")
	host.Shows(t, "read only")
	host.Press(input.Esc)
	host.Shows(t, "❯ shell branch")
	host.Press(input.Enter)
	host.Shows(t, "/ shell branch  1/1")
	clickDisplayedLabel(t, host, "tab approval")
	host.Shows(t, "Deny once")
	host.Shows(t, "read only")
	host.Press(input.Esc)
	host.Shows(t, "/ shell branch")
	clickDisplayedLabel(t, host, "esc close")
	host.Shows(t, "tab approval")
	snapshot, err := connection.GetSession(t.Context(), session.ID)
	if err != nil || len(snapshot.Interrupts) != 1 {
		t.Fatalf("opening the form resolved the request: %+v, %v", snapshot.Interrupts, err)
	}
}

func TestTerminalEditedApprovalClicksKeepTheDecisionPending(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeInteractiveModel))
	t.Cleanup(provider.Close)
	connection, session := openTerminalIntegrationRuntime(t, provider.URL)
	host := openSessionNavigationTerminal(t, connection, session)
	host.Type("exercise the shell branch")
	host.Press(input.Enter)
	host.Shows(t, "1. Allow once")
	host.Type("5")
	host.Press(input.Enter)
	host.Shows(t, "Edit tool arguments")
	host.Send(input.Key{Code: input.Character, Rune: 'a', Mods: input.Alt})
	host.Type(`{"command":"printf replacement","description":"Review replacement"}`)
	host.Send(input.Key{Code: input.Character, Rune: 's', Mods: input.Ctrl})
	host.Shows(t, "Allow edited once")
	host.Type("2")
	clickDisplayedLabel(t, host, "left/right scope")
	host.Shows(t, "Always allow edited in this workspace")
	clickDisplayedLabel(t, host, "Edited · Review replacement")
	host.Shows(t, "Pending · Always allow edited in this workspace")
	host.Shows(t, "printf original")
	host.Shows(t, "printf replacement")
	host.Press(input.Esc)
	clickDisplayedLabel(t, host, "3. Deny original once")
	host.Shows(t, "● 3. Deny original once")
	clickDisplayedLabel(t, host, "1. Allow edited once")
	host.Shows(t, "● 1. Allow edited once")
	host.Shows(t, "printf replacement")
	snapshot, err := connection.GetSession(t.Context(), session.ID)
	if err != nil || len(snapshot.Interrupts) != 1 {
		t.Fatalf("inspecting and changing the decision resolved the request: %+v, %v", snapshot.Interrupts, err)
	}
}

func TestTerminalLiveSearchOpensTheDisplayedQuestion(t *testing.T) {
	provider, respond := runtimefixture.PausedInteractiveModel(t)
	connection, session := openTerminalIntegrationRuntime(t, provider)
	host := openSessionNavigationTerminal(t, connection, session)
	if !host.Type("exercise the question branch") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the question request")
	}
	host.Shows(t, "working")
	host.Send(input.Key{Code: input.Character, Rune: 'f', Mods: input.Ctrl})
	host.Shows(t, "Find in the conversation")
	host.Type("exercise")
	host.Shows(t, "1/1")
	respond()
	clickDisplayedLabel(t, host, "tab question")
	host.Shows(t, "Question · 1/3")
	host.Shows(t, "Describe intent")
	host.Type(" ")
	host.Press(input.Enter)
	host.Shows(t, "the written answer is blank")
	host.Press(input.Backspace)
	host.Type("Review the proposal")
	host.Press(input.Enter)
	host.Shows(t, "Choose platform")
	host.Press(input.Esc)
	host.Shows(t, "Review the proposal")
	host.Press(input.Esc)
	host.Shows(t, "❯ exercise")
	host.Shows(t, "tab question")
}

func TestTerminalReaderAndSearchClicksKeepTheQuotedDraft(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeInteractiveModel))
	t.Cleanup(provider.Close)
	connection, session := openTerminalIntegrationRuntime(t, provider.URL)
	host := openSessionNavigationTerminal(t, connection, session)
	host.Type("show the release checklist")
	host.Press(input.Enter)
	host.Shows(t, "completed")
	host.Send(input.Key{Code: input.End, Mods: input.Ctrl})
	host.Shows(t, "skip last")
	host.Type("draft!")
	host.Press(input.Left)
	host.Press(input.Tab)
	host.Type("v")
	host.Shows(t, "esc close")
	clickDisplayedLabel(t, host, "Checklist")
	host.Shows(t, "enter quote")
	host.Press(input.Esc)
	host.Shows(t, "v select")
	clickDisplayedLabel(t, host, "/ find")
	host.Shows(t, "Find in the reader")
	host.Type("item")
	host.Shows(t, "1/2")
	clickDisplayedLabel(t, host, "enter keep")
	host.Shows(t, "/ item  1/2")
	host.Type("n")
	host.Shows(t, "/ item  2/2")
	host.Type("r")
	host.Shows(t, "Markdown")
	clickDisplayedLabel(t, host, "v select")
	host.Shows(t, "enter quote")
	host.Type("k")
	host.Shows(t, "2 rows")
	host.Press(input.Enter)
	host.Shows(t, "> item 你好")
	host.Shows(t, "> item two")

	host.Send(input.Key{Code: input.Character, Rune: 'f', Mods: input.Ctrl})
	host.Shows(t, "Find in the conversation")
	host.Type("release notes")
	host.Shows(t, "1/8")
	host.Press(input.Enter)
	host.Press(input.F3)
	host.Shows(t, "Find release notes  2/8")
	clickDisplayedLabel(t, host, "esc clear")
	host.Shows(t, "search cleared")
	host.Shows(t, "draft")
	host.Shows(t, "> item 你好")
	host.Shows(t, "> item two")
	host.Shows(t, "enter send")
}

func clickDisplayedLabel(t *testing.T, host *uitest.Host, label string) {
	t.Helper()
	// A PTY can see the last byte before Oolong commits the matching hit map.
	// Repaint acknowledges both. Pointer binds the click before it is queued.
	host.Shows(t, label)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	frame, err := host.Repaint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	screen, err := ptytest.DecodeScreen(ptytest.Size{Cols: frame.Width, Rows: frame.Height}, frame.Frame)
	if err != nil {
		t.Fatal(err)
	}
	for y, row := range screen.Rows() {
		if before, _, found := strings.Cut(row, label); found {
			pos := image.Pt(text.Width(before), y)
			for _, action := range []input.MouseAction{input.MouseDown, input.MouseUp} {
				if !host.Pointer(input.Mouse{Pos: pos, Button: input.ButtonLeft, Action: action}) {
					t.Fatalf("terminal refused pointer action %v on %q", action, label)
				}
			}
			return
		}
	}
	t.Fatalf("no visible cell for %q", label)
}
