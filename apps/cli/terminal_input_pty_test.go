package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestInteractiveReadOpensTheRequestedLineBeyondTheFirstWindow(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	path := filepath.Join(hosted.workspace, "log.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", (1<<20)+1)+"\nRIGHT_LINE\nnext"), 0600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 111, Rows: 29}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/read log.txt:2\r")
	waitForVisibleTerminalText(t, session, "2│ RIGHT_LINE", "3│ next")
	quitInteractiveSession(t, session)
}

func TestInteractiveReadKeepsTheServedLastLine(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	path := filepath.Join(hosted.workspace, "code.txt")
	if err := os.WriteFile(path, []byte("start\r\n\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 111, Rows: 29}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/read code.txt:3\r")
	waitForVisibleTerminalText(t, session, "3 lines", "1│ start", "3│")
	quitInteractiveSession(t, session)
}

func TestInteractiveSearchOpensTheRequestedLineOfRenderedText(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	path := filepath.Join(hosted.workspace, "source.txt")
	// The reader removes the bell. Only the last line contains the literal in the file.
	source := "ne\x07edle\n" + strings.Repeat("other lines\n", 25) + "requested needle here"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 111, Rows: 21}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/grep needle\r")
	waitForVisibleTerminalText(t, session, "source.txt:27", "1 match")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "27│ requested needle here", "/ needle  2/2")
	quitInteractiveSession(t, session)
}

func TestInteractiveSearchDoesNotReadAnotherFileAtTheMatchedPath(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	path := filepath.Join(hosted.workspace, "notes.txt")
	if err := os.WriteFile(path, []byte("first\nneedle"), 0600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 111, Rows: 29}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/grep needle\r")
	waitForVisibleTerminalText(t, session, "notes.txt:2", "needle")
	if err := os.WriteFile(path, []byte("first\nDIFFERENT_TEXT"), 0600); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "the files have changed in the meantime")
	quitInteractiveSession(t, session)
}

func TestInteractiveDraftSurvivesFilePickingAndHistorySearch(t *testing.T) {
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "brief notes.md"), []byte("local evidence"), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 24}, nil, "--cwd", local)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/attach\r")
	waitForVisibleTerminalText(t, session, "Attach local file", "brief notes.md")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "previous request\r")
	waitForVisibleTerminalText(t, session, "input received", "completed", "Ask flame")
	writeTerminalInput(t, session, "参考 !\x1b[D\x18")
	waitForVisibleTerminalText(t, session, "Shortcuts", "search keys or actions")
	writeTerminalInput(t, session, "attach")
	waitForVisibleTerminalText(t, session, "❯ attach", "❯ alt+o", "Attach a local file · Composer")
	writeTerminalInput(t, session, "\x1baalt+o")
	waitForVisibleTerminalText(t, session, "❯ alt+o  ", "❯ alt+o             Attach a local file · Composer", "Recall the next prompt")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "alt+o · Attach a local file", "参考 !", "completed")
	writeTerminalInput(t, session, "\x1bo")
	waitForVisibleTerminalText(t, session, "Attach local file", "brief notes.md")
	writeTerminalInput(t, session, "brf")
	waitForVisibleTerminalText(t, session, "❯ brf", "brief notes.md")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "参考 @brief notes.md !", "alt+x manage")
	writeTerminalInput(t, session, "\x1b[C\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "esc deselect")
	writeTerminalInput(t, session, "\x1br")
	waitForVisibleTerminalText(t, session, "Prompt history", "search prompts")
	writeTerminalInput(t, session, "previous")
	waitForVisibleTerminalText(t, session, "❯ previous  ", "previous request")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "History 1/1", "esc restore", "❯ previous request")
	writeTerminalInput(t, session, "\x1b")
	waitForVisibleTerminalText(t, session, "参考 @brief notes.md !", "alt+x manage")
	writeTerminalInput(t, session, "replace")
	waitForVisibleTerminalText(t, session, "参考 @brief notes.md replace", "alt+x manage")
	writeTerminalInput(t, session, "\x1f")
	waitForVisibleTerminalText(t, session, "参考 @brief notes.md !", "alt+x manage")
	writeTerminalInput(t, session, "\x1f")
	waitForVisibleTerminalText(t, session, "参考 !", "enter send")
	writeTerminalInput(t, session, "\x1bo")
	waitForVisibleTerminalText(t, session, "Attach local file", "brief notes.md")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "参考 !", "enter send")
	writeTerminalInput(t, session, "\x1b[1;3A")
	waitForVisibleTerminalText(t, session, "History 1/1", "previous request")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "参考 !", "enter send")
	writeTerminalInput(t, session, "\x1b[1;3A")
	waitForVisibleTerminalText(t, session, "History 1/1", "previous request")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "tab prompt", "❯ previous request")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "tab prompt", "参考 !")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "参考 !", "enter send")
	writeTerminalInput(t, session, "\x1b[122;10u")
	waitForVisibleTerminalText(t, session, "参考 @brief notes.md !", "alt+x manage", "esc deselect")
	writeTerminalInput(t, session, "\x1b[Dnext\x1bx")
	waitForVisibleTerminalText(t, session, "Attachments", "brief notes.md", "14 B", "enter detach")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "detached brief notes.md", "参考 next!")
	writeTerminalInput(t, session, "\x1f")
	screen := waitForVisibleTerminalText(t, session, "参考 @brief notes.md next!", "alt+x manage")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "detached brief notes.md") {
		t.Fatal("undo restored the attachment but kept the removal notice")
	}
	clickTerminalLabel(t, session, screen, "alt+x manage")
	waitForVisibleTerminalText(t, session, "Attachments", "brief notes.md", "esc close")
	writeTerminalInput(t, session, "\x1b[27u")
	screen = waitForVisibleTerminalText(t, session, "参考 @brief notes.md next!", "deepseek/deepseek-flash", "enter send")
	clickTerminalLabel(t, session, screen, "deepseek/deepseek-flash")
	waitForVisibleTerminalText(t, session, "Models", "search models")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "参考 @brief notes.md next!", "enter send")
	if snapshot := readPTYSession(t, observePTYRuntime(t, hosted.remote)); len(snapshot.Items.Runs) != 1 {
		t.Fatalf("draft navigation submitted a prompt: %+v", snapshot)
	}
	quitInteractiveSession(t, session)
}

func submittedUserTexts(snapshot conversation.View) []string {
	var messages []string
	for _, block := range snapshot.Transcript() {
		if block.Kind == conversation.BlockUser {
			messages = append(messages, block.Text)
		}
	}
	return messages
}

func TestInteractiveFoldedPasteKeepsOneEditAndSendsOriginalText(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 92, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	const block = "标题\r\n  first\r\n\r\nsecond\r\nthird\r\n第四行\r\nlast"
	const paste = "\x1b[200~" + block + "\x1b[201~"
	writeTerminalInput(t, s, "earlier note\x03")
	waitForVisibleTerminalText(t, s, "draft cleared", "Ask flame")
	writeTerminalInput(t, s, "before !\x1b[D"+paste)
	screen := waitForVisibleTerminalText(t, s, "before", "Pasted 7 lines", "right expand")
	clickTerminalLabel(t, s, screen, "Pasted 7 lines")
	expanded := waitForVisibleTerminalText(t, s, "第四行", "last!")
	x, y := terminalLabelCell(t, expanded, "█│")
	writeTerminalInput(t, s, fmt.Sprintf("\x1b[<64;%d;%dM", x, y))
	waitForVisibleTerminalText(t, s, "before 标题", "第四行")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "❯ before !")
	writeTerminalInput(t, s, paste)
	waitForVisibleTerminalText(t, s, "Pasted 7 lines")
	writeTerminalInput(t, s, "\x1b[1;3A")
	waitForVisibleTerminalText(t, s, "earlier note", "esc restore")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Pasted 7 lines", "right expand")
	writeTerminalInput(t, s, "\x1b[C?")
	waitForVisibleTerminalText(t, s, "last?!")
	writeTerminalInput(t, s, "\x1f\x1f")
	waitForVisibleTerminalText(t, s, "❯ before !")
	writeTerminalInput(t, s, paste)
	waitForVisibleTerminalText(t, s, "Pasted 7 lines")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "Ask flame")
	messages := submittedUserTexts(readPTYSession(t, connection))
	if len(messages) != 1 || messages[0] != "before "+strings.ReplaceAll(block, "\r\n", "\n")+"!" {
		t.Fatalf("Runtime received %q", messages)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveHistoryInsertsOnlyTextAtTheDraftCaret(t *testing.T) {
	local := t.TempDir()
	for _, name := range []string{"archive.md", "appendix.md", "current.md"} {
		if err := os.WriteFile(filepath.Join(local, name), []byte("contents of "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 92, Rows: 24}, nil, "--cwd", local, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "@arch")
	waitForVisibleTerminalText(t, s, "@arch", "tab attach", "❯ archive.md")
	writeTerminalInput(t, s, "\t@app")
	waitForVisibleTerminalText(t, s, "@app", "tab attach", "❯ appendix.md")
	body := strings.Repeat("a long introduction ", 6) + "\ncontext\n  目标文字"
	writeTerminalInput(t, s, "\t\x1b[200~"+body+"\x1b[201~")
	waitForVisibleTerminalText(t, s, "2 attachments", "目标文字")
	writeTerminalInput(t, s, "\x03")
	waitForVisibleTerminalText(t, s, "draft cleared", "Ask flame")
	writeTerminalInput(t, s, "more recent")
	waitForVisibleTerminalText(t, s, "❯ more recent")
	writeTerminalInput(t, s, "\x03")
	waitForVisibleTerminalText(t, s, "draft cleared", "Ask flame")
	writeTerminalInput(t, s, "参考 @curr")
	waitForVisibleTerminalText(t, s, "参考 @curr", "tab attach", "❯ current.md")
	writeTerminalInput(t, s, "\t!\x1b[D\x1br")
	waitForVisibleTerminalText(t, s, "Prompt history", "more recent", "tab insert text")
	writeTerminalInput(t, s, "\x1br")
	waitForVisibleTerminalText(t, s, "目标文字", "tab insert text")
	writeTerminalInput(t, s, "\x10")
	waitForVisibleTerminalText(t, s, "❯ more recent")
	writeTerminalInput(t, s, "\x0e")
	waitForVisibleTerminalText(t, s, "目标文字", "tab insert text")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "目标文字!", "1 attachment", "alt+x manage")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "参考 @current.md !")
	writeTerminalInput(t, s, "\x1br")
	waitForVisibleTerminalText(t, s, "Prompt history", "search prompts")
	if err := s.Resize(ptytest.Size{Cols: 50, Rows: 14}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, s, "appendix")
	waitForVisibleTerminalText(t, s, "Prompt history", "❯ appendix", "@appendix.md")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "目标文字!", "enter send")
	if err := s.Resize(ptytest.Size{Cols: 92, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "目标文字!", "1 attachment", "alt+x manage")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "Ask flame")
	snapshot := readPTYSession(t, connection)
	messages := submittedUserTexts(snapshot)
	if len(messages) != 1 || !strings.Contains(messages[0], "参考 "+body+"!") || strings.Contains(messages[0], "contents of ") {
		t.Fatalf("Runtime received %q", messages)
	}
	requireStoredAttachments(t, hosted.remote, snapshot.Info.ID, "contents of current.md")
	quitInteractiveSession(t, s)
}

func TestInteractiveStructuredPromptSurvivesEdits(t *testing.T) {
	local := t.TempDir()
	const contents = "structured attachment evidence"
	if err := os.WriteFile(filepath.Join(local, "brief.md"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	large := ptytest.Size{Cols: 96, Rows: 24}
	env := append(terminalTestEnvironment(t, map[string]string{"TERM": "xterm-256color", "LANG": "en_US.UTF-8"}), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	open := func(flag, value string) *ptytest.Session {
		t.Helper()
		return launchTerminalPTY(t, large, env, flag, value, "--cwd", local, "--notifications=false")
	}
	session := open("--workspace", hosted.workspace)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "see @br")
	waitForVisibleTerminalText(t, session, "tab attach", "❯ brief.md")
	if err := session.Resize(ptytest.Size{Cols: 81, Rows: 3}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, session, "i")
	waitForVisibleTerminalText(t, session, "see @bri")
	writeTerminalInput(t, session, "\tx")
	waitForVisibleTerminalText(t, session, "see @brix")
	if err := session.Resize(large); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, "enter send", "see @brix")
	writeTerminalInput(t, session, "\x1b[D")
	waitForVisibleTerminalText(t, session, "tab attach", "❯ brief.md")
	writeTerminalInput(t, session, "\x1b[13;1:1u")
	waitForVisibleTerminalText(t, session, "attached brief.md", "see @brief.md")
	writeTerminalInput(t, session, "\x1b[13;1:2u\x15\x19\x19")
	waitForVisibleTerminalText(t, session, "brief.md is already attached", "see @brief.md")
	writeTerminalInput(t, session, "note")
	waitForVisibleTerminalText(t, session, "see @brief.md note")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, "stashed prompt", "Ask flame")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, "restored stashed prompt", "see @brief.md note")
	writeTerminalInput(t, session, "\x1f!\x15")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x19")
	waitForVisibleTerminalText(t, session, "see @brief.md note!")
	id := readPTYSession(t, connection).Info.ID
	quitInteractiveSession(t, session)
	session = open("--session", id)
	waitForVisibleTerminalText(t, session, "see @brief.md note!", "enter send")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "input received", "completed", "tab read")
	messages := submittedUserTexts(readPTYSession(t, connection))
	if len(messages) != 1 || !strings.Contains(messages[0], "see note!") || strings.Contains(messages[0], contents) {
		t.Fatalf("Runtime received %q", messages)
	}
	writeTerminalInput(t, session, "\t\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "alt+u reuse", "tab prompt")
	writeTerminalInput(t, session, "\x1bu")
	waitForVisibleTerminalText(t, session, "❯ see note!", "enter send")
	snapshot := submitPTYTurn(t, session, connection, 2)
	waitForVisibleTerminalText(t, session, "Ask flame", "completed")
	requireStoredAttachments(t, hosted.remote, snapshot.Info.ID, contents)
	messages = submittedUserTexts(snapshot)
	if len(messages) != 2 || messages[1] != "see note!" {
		t.Fatalf("reusing a prompt must leave the file behind, got %q", messages)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveRepeatCannotConfirmQuitOrCancelRun(t *testing.T) {
	requirePTY(t)
	provider, dispatched := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	connection := observePTYRuntime(t, hosted.remote)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "draft\x1b[27;1:1u")
	waitForVisibleTerminalText(t, session, "press Esc again to stash", "❯ draft")
	writeTerminalInput(t, session, "\x1b[27;1:2u kept")
	afterRepeat := waitForVisibleTerminalText(t, session, "kept")
	if !strings.Contains(strings.Join(afterRepeat.Rows(), "\n"), "❯ draft kept") {
		t.Fatal("held Esc stashed the draft")
	}
	writeTerminalInput(t, session, "\x15")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x1b[113;5:1u")
	waitForVisibleTerminalText(t, session, "repeat ctrl+q")
	writeTerminalInput(t, session, "\x1b[113;5:2uhold this request\r")
	select {
	case <-dispatched:
	case <-time.After(15 * time.Second):
		t.Fatal("request never reached the model")
	}
	writeTerminalInput(t, session, "follow-up")
	waitForVisibleTerminalText(t, session, "follow-up")
	writeTerminalInput(t, session, "\x1b[99;5:1u")
	waitForVisibleTerminalText(t, session, "draft cleared", "to stop")
	writeTerminalInput(t, session, "\x1b[99;5:2ucontinued draft")
	waitForVisibleTerminalText(t, session, "continued draft", "enter queue")
	if _, active := readPTYSession(t, connection).ActiveRun(); !active {
		t.Fatal("held clear key canceled the run")
	}
	quitInteractiveSession(t, session)
}

func requireDraftSelection(t *testing.T, session *ptytest.Session, want string) {
	t.Helper()
	writeTerminalInput(t, session, "\x1bc")
	waitForTerminalCopy(t, session, want)
}

func TestInteractiveSelectionEditsCannotSendTheDraft(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "keep old\x1b[1;4D")
	selection := waitForVisibleTerminalText(t, session, "enter replace with newline", "alt+c copy", "esc deselect")
	clickTerminalLabel(t, session, selection, "alt+c copy")
	waitForTerminalCopy(t, session, "old")
	clickTerminalLabel(t, session, selection, "esc deselect")
	waitForVisibleTerminalText(t, session, "keep old", "enter send")
	writeTerminalInput(t, session, "\x1b[F\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "enter replace with newline", "esc deselect")
	requireDraftSelection(t, session, "d")
	writeTerminalInput(t, session, "\x1b[1;4D")
	writeTerminalInput(t, session, "\r新行")
	waitForVisibleTerminalText(t, session, "keep", "新行", "enter send")
	writeTerminalInput(t, session, "\x1b[97;9u")
	waitForVisibleTerminalText(t, session, "esc deselect")
	writeTerminalInput(t, session, "replacement")
	waitForVisibleTerminalText(t, session, "❯ replacement", "enter send")
	writeTerminalInput(t, session, "\x1b[122;9u")
	waitForVisibleTerminalText(t, session, "keep", "新行")
	writeTerminalInput(t, session, "\x1b[122;10u")
	waitForVisibleTerminalText(t, session, "❯ replacement")
	writeTerminalInput(t, session, "\x1b[1;2D\x1b[C!\r")
	waitForVisibleTerminalText(t, session, "input received", "completed", "tab read")
	prompts := submittedUserTexts(readPTYSession(t, observePTYRuntime(t, hosted.remote)))
	if len(prompts) != 1 || prompts[0] != "replacement!" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveSelectionFollowsCompoundTextAcrossSoftWraps(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 24}, nil)
	waitForVisibleTerminalText(t, session, "Ask flame")
	prefix := "校对 " + strings.Repeat("汉", 40) + "e\u0301▪️"
	const family = "👨‍👩‍👧‍👦"
	const developer = "👩🏽‍💻"
	draft := prefix + developer + "中XYZ" + family + "尾"
	writeTerminalInput(t, session, "\x1b[200~"+draft+"\x1b[201~\x1b[1;2D")
	narrow := waitForVisibleTerminalText(t, session, developer+"中XYZ", family+"尾", "esc deselect")
	requireDraftSelection(t, session, "尾")
	clickTerminalLabel(t, session, narrow, "尾")
	waitForVisibleTerminalText(t, session, "enter send")
	writeTerminalInput(t, session, "\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "esc deselect")
	if err := session.Resize(ptytest.Size{Cols: 132, Rows: 32}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, session, draft, "esc deselect")
	writeTerminalInput(t, session, "OK")
	waitForVisibleTerminalText(t, session, "中XYZOK尾", "enter send")
	writeTerminalInput(t, session, "\x1f")
	restored := waitForVisibleTerminalText(t, session, draft, "esc deselect")
	requireDraftSelection(t, session, family)
	clickTerminalLabel(t, session, restored, "中XYZ")
	waitForVisibleTerminalText(t, session, "enter send")
	writeTerminalInput(t, session, "\x1b[1;2D")
	waitForVisibleTerminalText(t, session, "esc deselect")
	writeTerminalInput(t, session, "改")
	want := prefix + "改中XYZ" + family + "尾"
	waitForVisibleTerminalText(t, session, want, "enter send")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "input received", "completed")
	prompts := submittedUserTexts(readPTYSession(t, observePTYRuntime(t, hosted.remote)))
	if len(prompts) != 1 || prompts[0] != want {
		t.Fatalf("submitted prompts = %q, want only %q", prompts, want)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveGrowingDraftKeepsThePreviousLineIntact(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 42, Rows: 16}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	const prefix = "one\ntwo\nthree\nfour\nfive\n"
	const last = "阶段 06 · 上海节点归档记录 36 条。"
	writeTerminalInput(t, s, "\x1b[200~"+prefix+last+"\x1b[201~")
	waitForVisibleTerminalText(t, s, "one", last)
	writeTerminalInput(t, s, "\x1b\r复核完毕")
	waitForVisibleTerminalText(t, s, "复核完毕")
	// Home, Up should reach the start of the same line we just left.
	writeTerminalInput(t, s, "\x1b[H\x1b[A!")
	view := submitPTYTurn(t, s, connection, 1)
	if prompts := submittedUserTexts(view); len(prompts) != 1 || prompts[0] != prefix+"!"+last+"\n复核完毕" {
		t.Fatalf("edited prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveExpandedPasteRetainsReadingPositionAcrossReflow(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 40, Rows: 14}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	line := strings.Repeat("核对", 23)
	batch := strings.Repeat("步骤 "+line+"\n", 8)
	const ending = "不要改写稿尾"
	draft := batch + "南桥 " + line + "\n" + batch + "\t\t" + ending
	writeTerminalInput(t, s, "\x1b[200~"+draft+"\x1b[201~")
	waitForVisibleTerminalText(t, s, "Pasted 18 lines", "不要", "right expand")
	if err := s.Resize(ptytest.Size{Cols: 120, Rows: 36}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "Pasted 18 lines", "步骤", ending, "right expand", "ctrl+_ undo paste")
	writeTerminalInput(t, s, "\x1b[C")
	expanded := waitForVisibleTerminalText(t, s, ending, "enter send", "ctrl+x shortcuts")
	x, y := terminalLabelCell(t, expanded, ending)
	writeTerminalInput(t, s, strings.Repeat(fmt.Sprintf("\x1b[<64;%d;%dM", x, y), 4))
	waitForVisibleTerminalText(t, s, "南桥 "+line)
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "南桥", "enter send")
	writeTerminalInput(t, s, "继续")
	waitForVisibleTerminalText(t, s, "稿尾继续")
	quitInteractiveSession(t, s)
}

func TestInteractiveLongPromptKeepsItsQuestionInView(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 120, Rows: 36}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	var pasted strings.Builder
	for i := range 20 {
		fmt.Fprintf(&pasted, "entry %02d of the log\n", i)
	}
	writeTerminalInput(t, s, "\x1b[200~"+pasted.String()+"Which entry failed?\x1b[201~")
	waitForVisibleTerminalText(t, s, "Pasted 21 lines")
	writeTerminalInput(t, s, "\r")
	folded := waitForVisibleTerminalText(t, s, "input received", "completed", "entry 00 of the log", "17 more lines", "Which entry failed?")
	if strings.Contains(strings.Join(folded.Rows(), "\n"), "entry 10 of the log") {
		t.Fatalf("a long prompt was not folded:\n%s", strings.Join(folded.Rows(), "\n"))
	}
	clickTerminalLabel(t, s, folded, "17 more lines")
	opened := waitForVisibleTerminalText(t, s, "entry 10 of the log", "Which entry failed?", "show less")
	clickTerminalLabel(t, s, opened, "show less")
	waitForVisibleTerminalText(t, s, "17 more lines", "Which entry failed?")
	quitInteractiveSession(t, s)
}

func TestInteractiveDraftResizeKeepsCaretAcrossReadingAndHistory(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 120, Rows: 36}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "previous message\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "Ask flame")
	line := strings.Repeat("核对", 23)
	draft := "first " + line + strings.Repeat("\n"+line, 4) + " last!"
	writeTerminalInput(t, s, "\x1b[200~"+draft+"\x1b[201~\x1b[1;2D")
	waitForVisibleTerminalText(t, s, "first "+line, line+" last!", "esc deselect")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "last!", "esc deselect")
	writeTerminalInput(t, s, "改")
	waitForVisibleTerminalText(t, s, "last改", "enter send")
	if err := s.Resize(ptytest.Size{Cols: 94, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "last改", "enter send")
	writeTerminalInput(t, s, "好")
	waitForVisibleTerminalText(t, s, "last改好")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "last!", "esc deselect")

	writeTerminalInput(t, s, "新")
	waitForVisibleTerminalText(t, s, "last新", "enter send")

	writeTerminalInput(t, s, "\t")
	preview := waitForVisibleTerminalText(t, s, "tab prompt", "first")
	x, y := terminalLabelCell(t, preview, "first")
	// Scrolling over the preview must not move the hidden draft.
	writeTerminalInput(t, s, fmt.Sprintf("\x1b[<64;%d;%dM\t", x, y))
	waitForVisibleTerminalText(t, s, "last新", "enter send")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "tab prompt", "first")
	if err := s.Resize(ptytest.Size{Cols: 120, Rows: 36}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "tab prompt", "first "+line)
	if err := s.Resize(ptytest.Size{Cols: 60, Rows: 14}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "tab prompt", "first")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "last新", "enter send")
	if err := s.Resize(ptytest.Size{Cols: 120, Rows: 36}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "first "+line, line+" last新")
	writeTerminalInput(t, s, "\x1b[1;3A")
	waitForVisibleTerminalText(t, s, "History 1/1", "previous message")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "History 1/1", "esc restore")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "last新", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveWideningTheDraftPreviewKeepsTheSelection(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 52, Rows: 18}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "previous message\r")
	waitForVisibleTerminalText(t, s, "input received", "tab read")

	draft := "Check " + strings.Repeat("明细 ", 12)
	writeTerminalInput(t, s, "\x1b[200~"+draft+"!\x1b[201~\x1b[1;2D")
	waitForVisibleTerminalText(t, s, "enter replace with newline", "明细 !")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "tab prompt", "Check 明细")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	preview := waitForVisibleTerminalText(t, s, "tab prompt", draft+"!")
	clickTerminalLabel(t, s, preview, "Check 明细")
	waitForVisibleTerminalText(t, s, "esc deselect")
	writeTerminalInput(t, s, "完成\r")
	waitForVisibleTerminalText(t, s, draft+"完成", "tab read")
	if prompts := submittedUserTexts(readPTYSession(t, connection)); !slices.Equal(prompts, []string{"previous message", draft + "完成"}) {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveSelectionKeepsTheWrappedRowAcrossCommandsAndStash(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	env := map[string]string{"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "NO_COLOR": "1"}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 100, Rows: 24}, env)
	waitForVisibleTerminalText(t, session, "Ask flame")

	// The next emoji needs two cells with just one left on the row.
	prefix := "中" + strings.Repeat("a", 87)
	tail := "👩🏽‍🚀" + strings.Repeat("b", 84) + "e\u0301尾"
	writeTerminalInput(t, session, "\x1b[200~保留\n"+prefix+tail+"\x1b[201~")
	waitForVisibleTerminalText(t, session, prefix, tail)
	writeTerminalInput(t, session, "\x1b[1;2A")
	waitForVisibleTerminalText(t, session, "esc deselect")
	writeTerminalInput(t, session, "\x10")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, prefix, tail, "esc deselect")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, "Ask flame", "stashed prompt")
	writeTerminalInput(t, session, "\x13")
	waitForVisibleTerminalText(t, session, prefix, tail, "esc deselect")
	writeTerminalInput(t, session, "\x1b[1;2A改")
	waitForVisibleTerminalText(t, session, "保留改", "enter send")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "input received", "completed")
	prompts := submittedUserTexts(readPTYSession(t, observePTYRuntime(t, hosted.remote)))
	if len(prompts) != 1 || prompts[0] != "保留改" {
		t.Fatalf("submitted prompts = %q, want only the edited first line", prompts)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveSearchFollowsOccurrenceOnSessionRefresh(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	binary := standaloneBinary(t)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x1b[200~ANCHOR first\n"+strings.Repeat("padding row\n", 44)+"ANCHOR second\x1b[201~")
	waitForVisibleTerminalText(t, session, "ANCHOR second")
	writeTerminalInput(t, session, "\r")
	waitForVisibleTerminalText(t, session, "ANCHOR first", "42 more lines", "ANCHOR second", "input received", "completed", "tab read")
	id := readPTYSession(t, connection).Info.ID
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	writeTerminalInput(t, session, "obsolete")
	waitForVisibleTerminalText(t, session, "obsolete", "No matches")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	writeTerminalInput(t, session, "\x1fANCHOR")
	waitForVisibleTerminalText(t, session, "Find in the conversation", "1/2", "ANCHOR first")
	writeTerminalInput(t, session, "\r")
	search := waitForVisibleTerminalText(t, session, "Find ANCHOR  1/2", "ANCHOR first", "shift+f3 prev", "f3 next", "Latest run completed")
	clickTerminalLabel(t, session, search, "f3 next")
	waitForVisibleTerminalText(t, session, "Find ANCHOR  2/2", "ANCHOR second", "completed")
	writeTerminalInput(t, session, "\tv")
	waitForVisibleTerminalText(t, session, "esc close", "/ ANCHOR  2/2", "ANCHOR second")
	writeTerminalInput(t, session, "q")
	waitForVisibleTerminalText(t, session, "tab prompt", "ANCHOR second")
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "tab read", "ANCHOR second")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation", "2/2")
	writeTerminalInput(t, session, "ANCH")
	waitForVisibleTerminalText(t, session, "1/2", "ANCHOR first")
	if err := session.Resize(ptytest.Size{Cols: 96, Rows: 20}); err != nil {
		t.Fatal(err)
	}
	env := append(terminalTestEnvironment(t, nil), "FLAME_CLI_RUNTIME_ENDPOINT="+hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN="+hosted.remote.Token)
	runTestBinary(t, binary, env, "run", "--session", id, "ANCHOR third")
	waitForVisibleTerminalText(t, session, "Find in the conversation", "1/3", "ANCHOR first")
	writeTerminalInput(t, session, "\x1b[27u")
	// Cancel returns to the occurrence in the refreshed transcript.
	waitForVisibleTerminalText(t, session, "Find ANCHOR  2/3", "ANCHOR second", "esc clear")
	writeTerminalInput(t, session, "\x1bOR")
	pinned := waitForVisibleTerminalText(t, session, "Find ANCHOR  3/3", "esc clear", "ANCHOR third", "↑ ANCHOR first", "ANCHOR second")
	clickTerminalLabel(t, session, pinned, "↑ ANCHOR first")
	jumped := waitForVisibleTerminalText(t, session, "alt+u reuse", "ANCHOR first", "tab prompt")
	if strings.Contains(strings.Join(jumped.Rows(), "\n"), "ANCHOR second") {
		t.Fatal("the pinned prompt did not jump back to the start of its turn")
	}
	writeTerminalInput(t, session, "\x1bOR")
	waitForVisibleTerminalText(t, session, "Find ANCHOR  1/3", "esc clear", "ANCHOR first")
	writeTerminalInput(t, session, "\x06")
	waitForVisibleTerminalText(t, session, "Find in the conversation")
	// The next-match key can arrive before the initial scan has finished.
	writeTerminalInput(t, session, "padding row\r\x1bOR")
	search = waitForVisibleTerminalText(t, session, "Find padding row  2/44", "esc clear")
	clickTerminalLabel(t, session, search, "esc clear")
	waitForVisibleTerminalText(t, session, "search cleared", "42 more lines", "ANCHOR third")
	quitInteractiveSession(t, session)
}

func TestInteractiveCancelSearchReturnsToThePageBeingRead(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	waitForVisibleTerminalText(t, s, "Ask flame")
	prompt := "ANCHOR first\n" + strings.Repeat("padding row\n", 23) +
		"review this paragraph\n" + strings.Repeat("padding row\n", 20) + "ANCHOR second"
	writeTerminalInput(t, s, "\x1b[200~"+prompt+"\x1b[201~")
	waitForVisibleTerminalText(t, s, "Pasted 46 lines")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "input received", "tab read")
	writeTerminalInput(t, s, "\x06ANCHOR")
	waitForVisibleTerminalText(t, s, "Find in the conversation", "1/2", "ANCHOR first")
	writeTerminalInput(t, s, "\r\x1bOR")
	waitForVisibleTerminalText(t, s, "Find ANCHOR  2/2", "ANCHOR second")

	// A match in the preview must not pull the reader away from this paragraph.
	writeTerminalInput(t, s, "\x1b[5~")
	waitForVisibleTerminalText(t, s, "Find ANCHOR  2/2", "review this paragraph")
	writeTerminalInput(t, s, "\x06ANCH")
	waitForVisibleTerminalText(t, s, "Find in the conversation", "1/2", "ANCHOR first")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Find ANCHOR  2/2", "review this paragraph")

	// Once the reader returns to the match, shrinking a preview without
	// results must not leave that match below the restored window.
	writeTerminalInput(t, s, "\x1bOR")
	waitForVisibleTerminalText(t, s, "Find ANCHOR  1/2", "ANCHOR first")
	writeTerminalInput(t, s, "\x1bOR")
	waitForVisibleTerminalText(t, s, "Find ANCHOR  2/2", "ANCHOR second")
	writeTerminalInput(t, s, "\x06unmatched")
	waitForVisibleTerminalText(t, s, "unmatched", "No matches")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "unmatched", "No matches")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Find ANCHOR  2/2", "ANCHOR second")
	if err := s.Resize(ptytest.Size{Cols: 52, Rows: 18}); err != nil {
		t.Fatal(err)
	}
	writeTerminalInput(t, s, "draft!\x1b[D\x1bOR")
	waitForVisibleTerminalText(t, s, "Find ANCHOR  1/2", "ANCHOR first", "draft!")
	writeTerminalInput(t, s, "\t")
	reading := waitForVisibleTerminalText(t, s, "tab prompt", "Find ANCHOR  1/2", "esc clear", "↓")
	clickTerminalLabel(t, s, reading, "↓")
	waitForVisibleTerminalText(t, s, "input received", "Find ANCHOR  1/2", "tab prompt")
	writeTerminalInput(t, s, "\t?")
	waitForVisibleTerminalText(t, s, "draft?!", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveAgentDashboardSelectionStaysInTheDraft(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	config := filepath.Join(t.TempDir(), "keys.yaml")
	bindings := "keys:\n  send: ['f4']\n  newline: ['enter', 'alt+enter']\n"
	if err := os.WriteFile(config, []byte(bindings), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--config", config)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "outside!\x1b[D\x1c")
	waitForVisibleTerminalText(t, s, "Agent Dashboard", "tab reply")
	writeTerminalInput(t, s, "?")
	waitForVisibleTerminalText(t, s, "Agent shortcuts", "search keys")
	writeTerminalInput(t, s, "enter")
	waitForVisibleTerminalText(t, s, "Open the selected agent · List", "Insert a line break · Draft")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "enter open", "tab reply")
	writeTerminalInput(t, s, "\t保留稿\x1b[1;2D")
	marked := waitForVisibleTerminalText(t, s, "f4 replace with newline", "esc deselect")
	requireDraftSelection(t, s, "稿")
	writeTerminalInput(t, s, "\x1b[27u"+terminalClickSequence(t, marked, "replace with newline"))
	waitForVisibleTerminalText(t, s, "保留稿", "f4 send", "enter newline")
	writeTerminalInput(t, s, "原文")
	waitForVisibleTerminalText(t, s, "❯ 保留原文稿")
	writeTerminalInput(t, s, "\x1b[F\x1b[1;2D")
	waitForVisibleTerminalText(t, s, "esc deselect")
	writeTerminalInput(t, s, "\x1bOS首段旧")
	waitForVisibleTerminalText(t, s, "保留原文", "首段旧", "f4 send")
	writeTerminalInput(t, s, "\x1b[1;2D")
	selection := waitForVisibleTerminalText(t, s, "f4 replace with newline", "esc deselect")
	requireDraftSelection(t, s, "旧")
	clickTerminalLabel(t, s, selection, "replace with newline")
	waitForVisibleTerminalText(t, s, "首段", "f4 send")
	writeTerminalInput(t, s, "末段旧\x1b[1;2D")
	waitForVisibleTerminalText(t, s, "末段旧", "esc deselect")
	writeTerminalInput(t, s, "\x13完成")
	waitForVisibleTerminalText(t, s, "完成", "f4 send")
	writeTerminalInput(t, s, "\x13")
	waitForVisibleTerminalText(t, s, "input received", "❯ outside!")
	writeTerminalInput(t, s, " again")
	waitForVisibleTerminalText(t, s, "❯ outside again!")
	prompts := submittedUserTexts(readPTYSession(t, observePTYRuntime(t, hosted.remote)))
	if !slices.Equal(prompts, []string{"保留原文\n首段\n末段\n完成"}) {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveCommandAliasesAndDashboardEditingScopes(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	config := filepath.Join(t.TempDir(), "keys.yaml")
	if err := os.WriteFile(config, []byte("keys:\n  new-session: ['ctrl+l']\n  stash-prompt: ['q']\n  search: ['f4']\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 120, Rows: 32}, nil, "--config", config)
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "/permissions")
	waitForVisibleTerminalText(t, session, "/approval", "enter run")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "❯ /permissions", "enter run", "ctrl+x shortcuts")
	writeTerminalInput(t, session, "\x15")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x10")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "permissions")
	waitForVisibleTerminalText(t, session, "permissions", "/approval")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "\x1c")
	screen := waitForVisibleTerminalText(t, session, "Agent Dashboard", "1 idle", "ctrl+l new")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "ctrl+l workspace") {
		t.Fatal("shadowed workspace shortcut is still advertised")
	}
	writeTerminalInput(t, session, "\x0c")
	waitForVisibleTerminalText(t, session, "New agent in ")
	writeTerminalInput(t, session, "preq\x1b[47;5uEND")
	waitForVisibleTerminalText(t, session, "preqEND", "New agent in ")
	writeTerminalInput(t, session, "\x15private draft")
	waitForVisibleTerminalText(t, session, "private draft")
	writeTerminalInput(t, session, "\x15")
	waitForVisibleTerminalText(t, session, "New agent in ")
	writeTerminalInput(t, session, "\t\t")
	waitForVisibleTerminalText(t, session, "Reply to ")
	writeTerminalInput(t, session, "\x19other reply")
	screen = waitForVisibleTerminalText(t, session, "other reply")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "private draft") {
		t.Fatal("kill history crossed agent targets")
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveTypingAndActionsFollowTheVisibleTarget(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	full := ptytest.Size{Cols: 112, Rows: 28}
	s := startTerminalPTY(t, hosted, full, nil, "--notifications=false")
	resize := func(size ptytest.Size) {
		t.Helper()
		if err := s.Resize(size); err != nil {
			t.Fatal(err)
		}
	}
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "one local turn\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "tab read")
	writeTerminalInput(t, s, "\x1b[9;5u")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "tab prompt")
	writeTerminalInput(t, s, "\x1b[57400;1u2KPAD")
	waitForVisibleTerminalText(t, s, "❯ 12KPAD", "enter send")
	writeTerminalInput(t, s, "\x15")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "\x10")
	waitForVisibleTerminalText(t, s, "Commands", "search commands")
	writeTerminalInput(t, s, "ren")
	waitForVisibleTerminalText(t, s, "/rename", "ren")
	resize(ptytest.Size{Cols: 94, Rows: 3})
	writeTerminalInput(t, s, "ame")
	waitForVisibleTerminalText(t, s, "rename")
	writeTerminalInput(t, s, "\rZ9")
	waitForVisibleTerminalText(t, s, "renameZ9")
	resize(full)
	waitForVisibleTerminalText(t, s, "Commands", "renameZ9", "No matches")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "/timeline\r")
	waitForVisibleTerminalText(t, s, "Timeline", "one local turn", "alt+f fork")
	writeTerminalInput(t, s, "\x1b[102;3:2uone")
	waitForVisibleTerminalText(t, s, "Timeline", "❯ one", "❯ one local turn")
	resize(ptytest.Size{Cols: 94, Rows: 3})
	writeTerminalInput(t, s, " local")
	screen := waitForVisibleTerminalText(t, s, "one local")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "one local turn") {
		t.Fatal("timeline row still visible")
	}
	writeTerminalInput(t, s, "\x1b[102;3:1uX")
	waitForVisibleTerminalText(t, s, "one localX")
	resize(full)
	waitForVisibleTerminalText(t, s, "Timeline", "one localX", "No matches")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Ask flame")
	page, err := connection.ListSessions(t.Context(), conversation.SessionQuery{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("unexpected fork, sessions %d, error %v", len(page.Items), err)
	}
	resize(ptytest.Size{Cols: 82, Rows: 26})
	writeTerminalInput(t, s, "\x1c")
	waitForVisibleTerminalText(t, s, "Agent Dashboard", "1 idle")
	writeTerminalInput(t, s, "?")
	guide := waitForVisibleTerminalText(t, s, "Agent shortcuts", "search keys", "enter show hint")
	if strings.Contains(strings.Join(guide.Rows(), "\n"), "enter open") {
		t.Fatal("the covered list still offers to open a session")
	}
	writeTerminalInput(t, s, "pending")
	waitForVisibleTerminalText(t, s, "❯ pending", "❯ ctrl+y", "Pending new agents")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Agent Dashboard", "enter open", "ctrl+y · Pending new agents", "search sessions")
	writeTerminalInput(t, s, "?")
	waitForVisibleTerminalText(t, s, "Agent shortcuts", "search keys")
	writeTerminalInput(t, s, "?")
	waitForVisibleTerminalText(t, s, "Agent Dashboard", "enter open")

	writeTerminalInput(t, s, "\x0echeck!\x1b[D\x10")
	waitForVisibleTerminalText(t, s, "Agent commands", "search commands")
	writeTerminalInput(t, s, "shortcuts")
	waitForVisibleTerminalText(t, s, "❯ shortcuts", "❯ /shortcuts")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Agent shortcuts", "search keys")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "New agent in ", "check!", "tab list")
	writeTerminalInput(t, s, " again")
	waitForVisibleTerminalText(t, s, "❯ check again!", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveNarrowShortcutsFollowFocusAndPreserveTheDraft(t *testing.T) {
	config := filepath.Join(t.TempDir(), "keys.yaml")
	bindings := "keys:\n  shortcuts: ['f5']\n  next-match: ['f4']\n  previous-match: ['shift+f4']\n"
	if err := os.WriteFile(config, []byte(bindings), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 52, Rows: 18}, map[string]string{"NO_COLOR": "1"}, "--config", config)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "南桥 east · 南桥 west")
	draft := waitForVisibleTerminalText(t, s, "南桥 west", "enter send", "f5 shortcuts")
	clickTerminalLabel(t, s, draft, "f5 shortcuts")
	waitForVisibleTerminalText(t, s, "Shortcuts", "❯ enter", "Send, or queue")
	writeTerminalInput(t, s, "prompts")
	waitForVisibleTerminalText(t, s, "❯ alt+r", "Search earlier prompts", "esc close")
	writeTerminalInput(t, s, "\x1bactrl+space")
	waitForVisibleTerminalText(t, s, "❯ ctrl+space", "❯ f8", "Dictate text")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "f8 / ctrl+space · Dictate text", "❯ 南桥 east · 南桥 west", "enter send")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "tab read")
	writeTerminalInput(t, s, "检查!\x1b[D\t")
	reading := waitForVisibleTerminalText(t, s, "检查!", "tab prompt", "f5 shortcuts")
	clickTerminalLabel(t, s, reading, "f5 shortcuts")
	waitForVisibleTerminalText(t, s, "Shortcuts", "Read the selected")
	writeTerminalInput(t, s, "\x1b[27u\x06南桥\r")
	match := waitForVisibleTerminalText(t, s, "Find 南桥  1/2", "next", "esc clear", "检查!")
	clickTerminalLabel(t, s, match, "next")
	waitForVisibleTerminalText(t, s, "Find 南桥  2/2", "esc clear")
	if err := s.Resize(ptytest.Size{Cols: 96, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	match = waitForVisibleTerminalText(t, s, "Find 南桥  2/2", "shift+f4 prev", "f4 next")
	clickTerminalLabel(t, s, match, "shift+f4 prev")
	waitForVisibleTerminalText(t, s, "Find 南桥  1/2")
	writeTerminalInput(t, s, "\x1bOS")
	waitForVisibleTerminalText(t, s, "Find 南桥  2/2", "esc clear")
	if err := s.Resize(ptytest.Size{Cols: 32, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "2/2", "esc clear")
	writeTerminalInput(t, s, "\x06东岸")
	preview := waitForVisibleTerminalText(t, s, "No matches", "esc cancel")
	clickTerminalLabel(t, s, preview, "esc cancel")
	waitForVisibleTerminalText(t, s, "2/2", "esc clear")
	writeTerminalInput(t, s, "\x06东岸\r")
	miss := waitForVisibleTerminalText(t, s, "No matches", "esc clear")
	clickTerminalLabel(t, s, miss, "esc clear")
	waitForVisibleTerminalText(t, s, "search cleared", "tab prompt")
	if err := s.Resize(ptytest.Size{Cols: 52, Rows: 18}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "tab prompt", "f5 shortcuts")
	writeTerminalInput(t, s, "\t通过")
	waitForVisibleTerminalText(t, s, "❯ 检查通过!", "enter send", "f5 shortcuts")
	writeTerminalInput(t, s, "\x1b[15~")
	waitForVisibleTerminalText(t, s, "Shortcuts", "search keys")
	writeTerminalInput(t, s, "\x1b[1;5F")
	waitForVisibleTerminalText(t, s, "❯ esc", "Clear the selection")
	if err := s.Resize(ptytest.Size{Cols: 32, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, "❯ esc", "Clear the", "enter show hint")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "esc / q", "selection or close", "page", "❯ 检查通过!")
	writeTerminalInput(t, s, "了")
	waitForVisibleTerminalText(t, s, "❯ 检查通过了!", "enter send")
	if prompts := submittedUserTexts(readPTYSession(t, observePTYRuntime(t, hosted.remote))); len(prompts) != 1 || prompts[0] != "南桥 east · 南桥 west" {
		t.Fatalf("unexpected submissions while using the guide and search: %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveCompletionAndRepeatFollowEffectiveBindings(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "keys.yaml")
	captured := filepath.Join(root, "captured.txt")
	bindings := "keys:\n  command-palette: ['tab', 'f5 f6']\n  stash-prompt: ['f5']\n  send: ['f4']\n  newline: ['enter', 'alt+enter']\n"
	for name, body := range map[string]string{config: bindings, filepath.Join(root, "brief.md"): "file contents"} {
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	session := startTerminalPTY(t, hosted, ptytest.Size{Cols: 120, Rows: 31}, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8",
		"FLAME_EDITOR": "sh -c 'cp \"$1\" \"$FLAME_TEST_EDITOR_INPUT\"' sh", "FLAME_TEST_EDITOR_INPUT": captured,
	}, "--cwd", root, "--config", config, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "see \x18")
	waitForVisibleTerminalText(t, session, "Shortcuts", "search keys or actions")
	writeTerminalInput(t, session, "collapse message")
	waitForVisibleTerminalText(t, session, "❯ enter", "Expand or collapse the entry, or read a message · Conversation")
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "❯ see ", "f4 send", "enter newline", "ctrl+x shortcuts")
	writeTerminalInput(t, session, "@bri")
	screen := waitForVisibleTerminalText(t, session, "❯ brief.md", "f4 attach")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "tab attach") {
		t.Fatal("completion advertised a shortcut claimed by the palette")
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "see @bri", "f4 attach")
	writeTerminalInput(t, session, "\x1b[15~")
	waitForVisibleTerminalText(t, session, "f5 → f6 command-palette")
	settled := waitForVisibleTerminalText(t, session, "stashed prompt", "Ask flame", "f5 restore")
	if strings.Contains(strings.Join(settled.Rows(), "\n"), "f5 → f6") {
		t.Fatal("stale key sequence after delayed action")
	}
	writeTerminalInput(t, session, "First\x1b[13;1:1u\x1b[13;1:2uSecond\x1b[13;3:1u\x1b[13;3:2uThird")
	waitForVisibleTerminalText(t, session, "First", "Second", "Third")
	writeTerminalInput(t, session, "\x05")
	waitForVisibleTerminalText(t, session, "updated prompt from external editor")
	contents, err := os.ReadFile(captured)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "First\n\nSecond\n\nThird" {
		t.Fatalf("repeated newline changed with its binding: %q", contents)
	}
	writeTerminalInput(t, session, "\x03")
	waitForVisibleTerminalText(t, session, "draft cleared", "Ask flame")
	writeTerminalInput(t, session, "summarize this\x1bOS")
	waitForVisibleTerminalText(t, session, "input received", "completed", "Ask flame")
	writeTerminalInput(t, session, "summ")
	screen = waitForVisibleTerminalText(t, session, "❯ summarize this  [right]")
	if strings.Contains(strings.Join(screen.Rows(), "\n"), "[tab]") {
		t.Fatal("inline suggestion advertised a shortcut claimed by the palette")
	}
	writeTerminalInput(t, session, "\t")
	waitForVisibleTerminalText(t, session, "Commands", "search commands")
	writeTerminalInput(t, session, "\x1b[27u")
	waitForVisibleTerminalText(t, session, "❯ summarize this  [right]", "f4 send")
	writeTerminalInput(t, session, "\x1bOS")
	connection := observePTYRuntime(t, hosted.remote)
	messages := submittedUserTexts(waitForFinishedRuns(t, connection, readPTYSession(t, connection).Info.ID, 2))
	if messages[1] != "summ" {
		t.Fatalf("opening the command palette changed the draft: %q", messages)
	}
	quitInteractiveSession(t, session)
}

func TestInteractiveSessionDraftsKeepSelectionAndSeparateUndo(t *testing.T) {
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "brief notes.md"), []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	first, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	second, err := connection.CreateSession(t.Context(), hosted.workspace)
	if err != nil {
		t.Fatal(err)
	}
	env := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token,
	})
	s := launchTerminalPTY(t, ptytest.Size{Cols: 120, Rows: 36}, env, "--session", first.ID, "--cwd", local)
	switchTo := func(query, name, prompt, hint string) {
		t.Helper()
		writeTerminalInput(t, s, "\x12")
		waitForVisibleTerminalText(t, s, "Sessions", "search sessions")
		writeTerminalInput(t, s, query)
		waitForVisibleTerminalText(t, s, query, "❯ ○ "+name)
		writeTerminalInput(t, s, "\r")
		waitForVisibleTerminalText(t, s, prompt, hint)
	}
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "discarded note\x03")
	waitForVisibleTerminalText(t, s, "draft cleared", "Ask flame")
	writeTerminalInput(t, s, "\x1b[200~检查 中文 !\n第二行 é\x1b[201~\x1b[A\x1b[F\x1b[D\x1bo")
	waitForVisibleTerminalText(t, s, "Attach local file", "brief notes.md")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "检查 中文 @brief notes.md !", "第二行 é", "alt+x manage")
	writeTerminalInput(t, s, "ABCD\x1b[1;2D\x1b[1;2D")
	waitForVisibleTerminalText(t, s, "ABCD!", "esc deselect")
	switchTo("id:"+second.ID[4:12], "Untitled", "Ask flame", "ctrl+x shortcuts")
	writeTerminalInput(t, s, "\x1fother!\x1b[D")
	waitForVisibleTerminalText(t, s, "❯ other!")
	switchTo("检查", "检查 中文 ABCD! · 1 attachment", "ABCD!", "esc deselect")
	writeTerminalInput(t, s, "\x1b[1;2Cy")
	waitForVisibleTerminalText(t, s, "检查 中文 @brief notes.md ABCy!", "第二行 é")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "ABCD!", "esc deselect")
	switchTo("other", "other!", "other!", "enter send")
	writeTerminalInput(t, s, "+")
	waitForVisibleTerminalText(t, s, "❯ other+!")
	switchTo("检查", "检查 中文 ABCD! · 1 attachment", "ABCD!", "esc deselect")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "检查 中文 @brief notes.md !", "alt+x manage")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "检查 中文 !", "第二行 é")
	writeTerminalInput(t, s, "\x1b[122;10u\x1b[122;10u")
	waitForVisibleTerminalText(t, s, "检查 中文 @brief notes.md ABCD!", "alt+x manage")
	writeTerminalInput(t, s, "\x1b[F\x1b[D\x1b[1;2D\x1b[1;2D\x1b[1;3A")
	waitForVisibleTerminalText(t, s, "History 1/1", "discarded note")
	quitInteractiveSession(t, s)

	s = launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 24}, env, "--session", first.ID, "--cwd", local)
	waitForVisibleTerminalText(t, s, "检查 中文 @brief notes.md ABCD!", "第二行 é", "alt+x manage")
	writeTerminalInput(t, s, "\x1f+")
	waitForVisibleTerminalText(t, s, "检查 中文 @brief notes.md AB+!", "第二行 é")
	quitInteractiveSession(t, s)

	s = launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 24}, env, "--session", second.ID, "--cwd", local)
	waitForVisibleTerminalText(t, s, "❯ other+!")
	writeTerminalInput(t, s, "\x1b[H\x1b[1;2C")
	waitForVisibleTerminalText(t, s, "esc deselect")
	quitInteractiveSession(t, s)
	s = launchTerminalPTY(t, ptytest.Size{Cols: 120, Rows: 36}, env, "--session", second.ID, "--cwd", local)
	waitForVisibleTerminalText(t, s, "❯ other+!", "esc deselect")
	writeTerminalInput(t, s, "O")
	waitForVisibleTerminalText(t, s, "❯ Other+!")
	quitInteractiveSession(t, s)
}

func TestInteractiveFirstDraftRetiresWelcomeActions(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil)
	welcome := waitForVisibleTerminalText(t, s, "Quick actions", "Agent dashboard", "Balanced")
	click := terminalClickSequence(t, welcome, "Agent dashboard")
	writeTerminalInput(t, s, "检查!\x1b[D"+click+"完成")
	draft := waitForVisibleTerminalText(t, s, "❯ 检查完成!", "enter send")
	if screen := strings.Join(draft.Rows(), "\n"); strings.Contains(screen, "Quick actions") {
		t.Fatalf("the first draft still offers welcome actions:\n%s", screen)
	}
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "tab read")
	prompts := submittedUserTexts(readPTYSession(t, observePTYRuntime(t, hosted.remote)))
	if !slices.Equal(prompts, []string{"检查完成!"}) {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveCompactDraftKeepsModeAndFileActions(t *testing.T) {
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "log.txt"), []byte("LOG_DATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 38, Rows: 10}, nil, "--cwd", local)
	waitForVisibleTerminalText(t, s, "Ask flame", "/ commands", "@ files", "Balanced")
	writeTerminalInput(t, s, "/attach log.txt\r")
	waitForVisibleTerminalText(t, s, "@log.txt", "1 attachment", "Balanced")
	writeTerminalInput(t, s, "Check the log!\x1b[D")
	draft := waitForVisibleTerminalText(t, s, "Check the log!", "Balanced", "enter send")
	clickTerminalLabel(t, s, draft, "Balanced")
	waitForVisibleTerminalText(t, s, "Approval mode", "● Balanced")
	writeTerminalInput(t, s, "\x1b[27u\x1bOQ")
	draft = waitForVisibleTerminalText(t, s, "Check the log!", "1 file", "Balanced", "shift+enter send")
	clickTerminalLabel(t, s, draft, "1 file")
	waitForVisibleTerminalText(t, s, "Attachments", "log.txt", "enter detach")
	writeTerminalInput(t, s, "\x1b[27u")
	draft = waitForVisibleTerminalText(t, s, "Check the log!", "Multiline", "shift+enter send")
	clickTerminalLabel(t, s, draft, "Multiline")
	waitForVisibleTerminalText(t, s, "1 attachment", "enter send")
	if err := s.Resize(ptytest.Size{Cols: 46, Rows: 12}); err != nil {
		t.Fatal(err)
	}
	draft = waitForVisibleTerminalText(t, s, "Check the log!", "deepseek-flash")
	clickTerminalLabel(t, s, draft, "deepseek-flash")
	waitForVisibleTerminalText(t, s, "search models", "deepseek/deepseek-flash")
	writeTerminalInput(t, s, "deepseek/deepseek-flash")
	waitForVisibleTerminalText(t, s, "❯ deepseek/deepseek-flash", "enter choose")
	writeTerminalInput(t, s, "\x1b[27u again")
	waitForVisibleTerminalText(t, s, "@log.txt Check the log again!", "enter send")
	view := submitPTYTurn(t, s, observePTYRuntime(t, hosted.remote), 1)
	requireStoredAttachments(t, hosted.remote, view.Info.ID, "LOG_DATA")
	quitInteractiveSession(t, s)
}

func TestInteractiveDraftWaitsForTheChosenModel(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 46, Rows: 12}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame", "deepseek-flash")
	writeTerminalInput(t, s, "review the notes\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "Ask flame")
	writeTerminalInput(t, s, "Check!\x1b[D\x06notes\r")
	waitForVisibleTerminalText(t, s, "Find notes", "1/1", "Check!")
	writeTerminalInput(t, s, "\x1b[Z")
	waitForVisibleTerminalText(t, s, "search models")
	writeTerminalInput(t, s, "v4-pro")
	waitForVisibleTerminalText(t, s, "deepseek/deepseek-v4-pro", "enter choose")
	change := link.pause("sessions.setDefaults")
	writeTerminalInput(t, s, "\r")
	waitForHeldRequest(t, change)
	pending := waitForVisibleTerminalText(t, s, "changing the model", "Check!")
	if rows := strings.Join(pending.Rows(), "\n"); strings.Contains(rows, "enter queue") || strings.Contains(rows, "enter send") {
		t.Fatalf("offered to submit a draft during the session change:\n%s", rows)
	}
	writeTerminalInput(t, s, " again\r")
	waitForVisibleTerminalText(t, s, "wait for the current session change", "Check again!")
	close(change.resume)
	waitForVisibleTerminalText(t, s, "input received", "completed", "Find notes", "Check again!", "deepseek/deepseek-v4-pro", "enter send")
	writeTerminalInput(t, s, " now")
	waitForVisibleTerminalText(t, s, "Check again now!", "completed")
	view := submitPTYTurn(t, s, connection, 2)
	if model := view.Session().DefaultModel(); model.Provider != "deepseek" || model.Model != "deepseek-v4-pro" {
		t.Fatalf("session model = %+v", model)
	}
	if prompts := submittedUserTexts(view); !slices.Equal(prompts, []string{"review the notes", "Check again now!"}) {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveSameNamedAttachmentsKeepTheirIdentity(t *testing.T) {
	local := t.TempDir()
	const path = "/2026-12-27/巡检记录/定期任务/每小时/报告/日志/集群核对日志.md"
	for city, data := range map[string]string{"上海": "FIRST_CITY", "杭州": "SECOND_CITY"} {
		name := filepath.Join(local, city+path)
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--cwd", local)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "/attach 上海"+path+"\r")
	waitForVisibleTerminalText(t, s, "@上海/", "1 attachment")
	writeTerminalInput(t, s, "/attach 杭州"+path+"\r")
	waitForVisibleTerminalText(t, s, "@上海/", "@杭州/", "2 attachments")
	writeTerminalInput(t, s, "\x1bx")
	waitForVisibleTerminalText(t, s, "Attachments", "上海"+path)
	writeTerminalInput(t, s, "\x1b[B")
	waitForVisibleTerminalText(t, s, "杭州"+path)
	writeTerminalInput(t, s, "上海")
	waitForVisibleTerminalText(t, s, "❯ 上海", "上海"+path)
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "Attachment path", "上海", "y copy")
	writeTerminalInput(t, s, "y")
	waitForVisibleTerminalText(t, s, "copied to the clipboard")
	name, err := filepath.EvalSymlinks(filepath.Join(local, "上海"+path))
	if err != nil {
		t.Fatal(err)
	}
	waitForTerminalCopy(t, s, name)
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "Attachments", "❯ 上海", "上海"+path)
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "detached 上海/", "1 attachment", "@杭州/")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "@上海/", "@杭州/", "2 attachments")
	writeTerminalInput(t, s, "Compare the logs")
	view := submitPTYTurn(t, s, observePTYRuntime(t, hosted.remote), 1)
	requireStoredAttachments(t, hosted.remote, view.Info.ID, "FIRST_CITY", "SECOND_CITY")
	waitForVisibleTerminalText(t, s, "1. @集群核对日志.md · 10 B", "2. @集群核对日志.md · 11 B", "input received")
	quitInteractiveSession(t, s)
}

func TestInteractiveStashRestoresSelectionBesideAnAttachmentAfterRestart(t *testing.T) {
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "brief notes.md"), []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	env := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token,
	})
	s := launchTerminalPTY(t, ptytest.Size{Cols: 120, Rows: 36}, env, "--workspace", hosted.workspace, "--cwd", local)
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "previous request\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "tab read")
	id := readPTYSession(t, connection).Info.ID
	writeTerminalInput(t, s, "\x1b[200~参考 !\n下一行\x1b[201~\x1b[A\x1b[F\x1b[D\x1bo")
	waitForVisibleTerminalText(t, s, "Attach local file", "brief notes.md")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "参考 @brief notes.md !", "下一行", "alt+x manage")
	writeTerminalInput(t, s, "here\x1b[1;2D\x1b[1;2D\x13")
	waitForVisibleTerminalText(t, s, "1 stashed", "Ask flame")
	quitInteractiveSession(t, s)

	s = launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 24}, env, "--session", id, "--cwd", local)
	waitForVisibleTerminalText(t, s, "1 stashed", "Ask flame")
	writeTerminalInput(t, s, "\x13")
	waitForVisibleTerminalText(t, s, "参考 @brief notes.md here!", "下一行", "alt+x manage")
	writeTerminalInput(t, s, "\x1b[1;2Cy")
	waitForVisibleTerminalText(t, s, "参考 @brief notes.md hery!", "下一行")
	writeTerminalInput(t, s, "\x1f")
	waitForVisibleTerminalText(t, s, "参考 @brief notes.md here!", "下一行")
	writeTerminalInput(t, s, "\x1b[F\x1b[D\x1b[1;3A")
	waitForVisibleTerminalText(t, s, "History 1/1", "previous request", "ctrl+s stash original")
	writeTerminalInput(t, s, "\x13")
	waitForVisibleTerminalText(t, s, "1 stashed", "Ask flame")
	writeTerminalInput(t, s, "/stashes\r")
	waitForVisibleTerminalText(t, s, "Stashed drafts", "brief notes.md")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "restored a copy of the stashed prompt", "参考 @brief notes.md here!")
	writeTerminalInput(t, s, "+")
	waitForVisibleTerminalText(t, s, "参考 @brief notes.md here+!", "下一行")
	writeTerminalInput(t, s, "\x1bs")
	waitForVisibleTerminalText(t, s, "2 stashed", "Ask flame")
	writeTerminalInput(t, s, "\x1b[A")
	waitForVisibleTerminalText(t, s, "previous request", "ctrl+s stash preview")
	writeTerminalInput(t, s, "\x1b[D\x13")
	waitForVisibleTerminalText(t, s, "3 stashed", "Ask flame")
	writeTerminalInput(t, s, "\x13+")
	waitForVisibleTerminalText(t, s, "❯ previous reques+t")
	writeTerminalInput(t, s, "\x03")
	waitForVisibleTerminalText(t, s, "draft cleared", "Ask flame", "ctrl+s restore")
	writeTerminalInput(t, s, "/stashes\r")
	waitForVisibleTerminalText(t, s, "Stashed drafts", "brief notes.md")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "2 stashed", "Ask flame")
	if snapshot := readPTYSession(t, connection); len(snapshot.Items.Runs) != 1 {
		t.Fatalf("stash navigation submitted a prompt: %+v", snapshot.Items.Runs)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveStopWhileBrowsingHistoryKeepsTheDraft(t *testing.T) {
	provider, _ := runtimefixture.HoldModelCall(t)
	hosted := startTestRuntime(t, provider)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 96, Rows: 24}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "earlier note\x03")
	waitForVisibleTerminalText(t, s, "draft cleared")
	writeTerminalInput(t, s, "\x1b[200~inspect\none\ntwo\nthree\nfour\nlast step\x1b[201~\r")
	waitForVisibleTerminalText(t, s, "ctrl+c stop")
	writeTerminalInput(t, s, "/sta")
	waitForVisibleTerminalText(t, s, "/status", "esc dismiss", "[stop]")
	writeTerminalInput(t, s, "\x1b[27u\x15keep this!\x1b[D\x1b[1;3A")
	long := waitForVisibleTerminalText(t, s, "History 2/2", "last step", "[stop]")
	// Changing the preview should leave the same stop control under the pointer.
	stop := terminalClickSequence(t, long, "[stop]")
	writeTerminalInput(t, s, "\x1b[A")
	waitForVisibleTerminalText(t, s, "History 1/2", "earlier note", "[stop]")
	writeTerminalInput(t, s, stop)
	waitForVisibleTerminalText(t, s, "Canceled", "esc restore")
	writeTerminalInput(t, s, "\x1b[27u draft")
	waitForVisibleTerminalText(t, s, "keep this draft!", "enter send")
	requireSingleCanceledRun(t, readPTYSession(t, connection).Items.Runs)
	quitInteractiveSession(t, s)
}

func TestInteractiveHistoryPreviewLeavesTheUnsentDraftOnRestart(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	env := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "FLAME_CLI_RUNTIME_ENDPOINT": hosted.remote.Endpoint, "FLAME_RUNTIME_TOKEN": hosted.remote.Token,
	})
	size := ptytest.Size{Cols: 96, Rows: 24}
	session := launchTerminalPTY(t, size, env, "--workspace", hosted.workspace, "--notifications=false")
	waitForVisibleTerminalText(t, session, "Ask flame")
	writeTerminalInput(t, session, "previous request\r")
	waitForVisibleTerminalText(t, session, "input received", "completed", "tab read")
	id := readPTYSession(t, connection).Info.ID
	writeTerminalInput(t, session, "discarded note\x03")
	waitForVisibleTerminalText(t, session, "draft cleared", "Ask flame")
	const draft = "keep this unsent draft"
	writeTerminalInput(t, session, draft+"\x1b[1;3A")
	waitForVisibleTerminalText(t, session, "History 2/2", "❯ discarded note")
	writeTerminalInput(t, session, "\x1b[5~")
	history := waitForVisibleTerminalText(t, session, "History 1/2", "❯ previous request")
	clickTerminalLabel(t, session, history, "discarded note")
	waitForVisibleTerminalText(t, session, "History 2/2", "❯ discarded note")
	quitInteractiveSession(t, session)

	reopened := launchTerminalPTY(t, size, env, "--session", id, "--notifications=false")
	screen := waitForVisibleTerminalText(t, reopened, "input received", "enter send")
	if !strings.Contains(strings.Join(screen.Rows(), "\n"), "❯ "+draft) {
		t.Fatalf("browsing history replaced the saved draft:\n%s", strings.Join(screen.Rows(), "\n"))
	}
	quitInteractiveSession(t, reopened)
}

func TestInteractiveMultilineDraftSurvivesStashChoiceAndTurnJump(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 132, Rows: 28}, nil, "--notifications=false")
	screen := waitForVisibleTerminalText(t, s, "Find a command", "Ask flame", "Balanced")
	clickTerminalLabel(t, s, screen, "Find a command")
	waitForVisibleTerminalText(t, s, "Commands", "search commands")
	writeTerminalInput(t, s, "multiline")
	waitForVisibleTerminalText(t, s, "❯ multiline", "❯ /multiline")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "Multiline on", "Ask flame")
	writeTerminalInput(t, s, "first line\rsecond line")
	waitForVisibleTerminalText(t, s, "first line", "second line", "shift+enter send")
	writeTerminalInput(t, s, "\x1b\r")
	single := waitForVisibleTerminalText(t, s, "input received", "completed", "Ask flame")
	if strings.Contains(strings.Join(single.Rows(), "\n"), "Recent turns") {
		t.Fatal("the automatic sidebar displaced the reading column")
	}
	writeTerminalInput(t, s, "\x1b[17~")
	waitForVisibleTerminalText(t, s, "Recent turns", "input received", "first line")
	writeTerminalInput(t, s, "\x1bOQ")
	waitForVisibleTerminalText(t, s, "Multiline off", "tab read")
	writeTerminalInput(t, s, "older draft\x13")
	waitForVisibleTerminalText(t, s, "1 stashed", "Ask flame")
	writeTerminalInput(t, s, "more recent draft\x13")
	waitForVisibleTerminalText(t, s, "2 stashed", "Ask flame")
	writeTerminalInput(t, s, "/stashes\r")
	waitForVisibleTerminalText(t, s, "Stashed drafts", "older draft", "more recent draft")
	writeTerminalInput(t, s, "older")
	waitForVisibleTerminalText(t, s, "❯ older", "❯ older draft")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "❯ older draft", "restored a copy of the stashed prompt")
	writeTerminalInput(t, s, "\x14")
	waitForVisibleTerminalText(t, s, "Jump to turn", "first line second line")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "tab prompt", "older draft")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "esc close", "first line", "second line")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "tab prompt", "older draft")
	writeTerminalInput(t, s, "\x1bq")
	waitForVisibleTerminalText(t, s, "older draft", "> first line", "> second line", "enter send")
	writeTerminalInput(t, s, "\x1f\r")
	screen = waitForVisibleTerminalText(t, s, "Recent turns  2", "completed", "Ask flame", "❯ older draft")
	clickTerminalLabel(t, s, screen, "❯ older draft")
	waitForVisibleTerminalText(t, s, "tab prompt")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "esc close", "older draft")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "tab prompt")
	prompts := submittedUserTexts(readPTYSession(t, observePTYRuntime(t, hosted.remote)))
	if len(prompts) != 2 || prompts[0] != "first line\nsecond line" || prompts[1] != "older draft" {
		t.Fatalf("submitted prompts = %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveSuggestionOnlySubmitsAcceptedText(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	connection := observePTYRuntime(t, hosted.remote)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 94, Rows: 22}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "Review 你好 👩‍💻\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "tab read")
	writeTerminalInput(t, s, "Review 你")
	waitForVisibleTerminalText(t, s, "❯ Review 你好 👩‍💻  [right]")
	writeTerminalInput(t, s, "\x1b[C!")
	waitForVisibleTerminalText(t, s, "❯ Review 你好 👩‍💻!")
	writeTerminalInput(t, s, "\x1f\x1f")
	screen := waitForVisibleTerminalText(t, s, "❯ Review 你好 👩‍💻  [right] [tab]")
	clickTerminalLabel(t, s, screen, "[right]")
	writeTerminalInput(t, s, "?")
	waitForVisibleTerminalText(t, s, "❯ Review 你好 👩‍💻?")
	writeTerminalInput(t, s, "\x1f\x1f")
	waitForVisibleTerminalText(t, s, "[right] [tab]")
	writeTerminalInput(t, s, "\t.")
	waitForVisibleTerminalText(t, s, "❯ Review 你好 👩‍💻.")
	writeTerminalInput(t, s, "\x1f\x1f")
	waitForVisibleTerminalText(t, s, "[right] [tab]")
	writeTerminalInput(t, s, "\x1b[27u\x1b[1;3A")
	waitForVisibleTerminalText(t, s, "esc restore", "❯ Review 你好")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "enter send", "❯ Review 你")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "tab prompt", "❯ Review 你")
	writeTerminalInput(t, s, "\t")
	waitForVisibleTerminalText(t, s, "enter send", "❯ Review 你")
	prompts := submittedUserTexts(submitPTYTurn(t, s, connection, 2))
	waitForVisibleTerminalText(t, s, "completed", "Ask flame")
	if len(prompts) != 2 || prompts[1] != "Review 你" {
		t.Fatalf("prompt history included an unaccepted completion: %q", prompts)
	}
	quitInteractiveSession(t, s)
}

func TestInteractivePlanSurvivesLayoutChangesWithoutReplacingTheDraft(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 132, Rows: 30}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	line := strings.Repeat("核对", 25)
	writeTerminalInput(t, s, "\x1b[200~exercise a long session plan\n"+line+"\x1b[201~\r")
	waitForVisibleTerminalText(t, s, line, "branch completed", "● completed", "step 2/6")
	if err := s.Resize(ptytest.Size{Cols: 156, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	waitForVisibleTerminalText(t, s, line, "Recent turns", "branch completed", "step 2/6")
	writeTerminalInput(t, s, "draft in progress\x1b[17~")
	rows := waitForVisibleTerminalText(t, s, "turn sidebar hidden", "step 2/6", "draft in progress").Rows()
	// The conversation has the same words in the row of the tool.
	status := slices.IndexFunc(rows, func(row string) bool {
		return strings.Contains(row, "● completed") && strings.Contains(row, "Plan step 2/6")
	})
	if status < 0 {
		t.Fatalf("the status row does not name the step:\n%s", strings.Join(rows, "\n"))
	}
	before, _, _ := strings.Cut(rows[status], "Plan step 2/6")
	writeTerminalInput(t, s, fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%[1]d;%[2]dm", text.Width(before)+1, status+1))
	waitForVisibleTerminalText(t, s, "Session plan", "1/6 completed", "○ Archive the supporting documents")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "draft in progress", "enter send")
	writeTerminalInput(t, s, "\x1b[17~")
	waitForVisibleTerminalText(t, s, "Recent turns", "step 2/6", "draft in progress")
	writeTerminalInput(t, s, "\x1b[18~")
	waitForVisibleTerminalText(t, s, "Session plan", "1/6 completed", "○ Archive the supporting documents")
	writeTerminalInput(t, s, "\x03")
	waitForVisibleTerminalText(t, s, "draft in progress", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveSidebarOpensOnlyTheChosenWorkspaceDiff(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.ServeInteractiveModel)
	init := exec.CommandContext(t.Context(), "git", "-C", hosted.workspace, "init", "--quiet", "--template=")
	init.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	if output, err := init.CombinedOutput(); err != nil {
		t.Fatalf("initialize test workspace: %v: %s", err, output)
	}
	const path = "--base note.txt"
	for name, body := range map[string]string{path: "selected change", "other.txt": "unrelated change"} {
		if err := os.WriteFile(filepath.Join(hosted.workspace, name), []byte(body+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 136, Rows: 28}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "check edits\r")
	waitForVisibleTerminalText(t, s, "input received", "completed", "2 changes")
	writeTerminalInput(t, s, "pending review")
	header := waitForVisibleTerminalText(t, s, "pending review", "2 changes")
	clickTerminalLabel(t, s, header, "2 changes")
	waitForVisibleTerminalText(t, s, "Workspace changes", "All 2 files", path, "other.txt")
	writeTerminalInput(t, s, "other")
	waitForVisibleTerminalText(t, s, "❯ other.txt")
	writeTerminalInput(t, s, "\r")
	waitForVisibleTerminalText(t, s, "other.txt · untracked", "unrelated change")
	writeTerminalInput(t, s, "b")
	waitForVisibleTerminalText(t, s, "Workspace changes", "❯ other.txt")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "❯ pending review", "enter send")
	writeTerminalInput(t, s, "\x1b[17~")
	waitForVisibleTerminalText(t, s, "input received", "completed", path, "other.txt")
	screen := waitForVisibleTerminalText(t, s, "pending review", path)
	clickTerminalLabel(t, s, screen, path)
	diff := waitForVisibleTerminalText(t, s, path+" · untracked", "selected change")
	if strings.Contains(strings.Join(diff.Rows(), "\n"), "unrelated change") {
		t.Fatal("the file name was interpreted as diff options")
	}
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "❯ pending review", "enter send")
	quitInteractiveSession(t, s)
}

func TestInteractiveSteerShortcutKeepsTheOriginalRun(t *testing.T) {
	resume := make(chan struct{})
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, resume))
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 102, Rows: 26}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "review now\r")
	waitForVisibleTerminalText(t, s, "Inspecting", "ctrl+c stop")
	connection := observePTYRuntime(t, hosted.remote)
	original, ok := readPTYSession(t, connection).ActiveRun()
	if !ok {
		t.Fatal("no active run during reasoning")
	}
	writeTerminalInput(t, s, "also check tests")
	waitForVisibleTerminalText(t, s, "ctrl+enter steer")
	writeTerminalInput(t, s, "\x12")
	waitForVisibleTerminalText(t, s, "Sessions", "❯ review now", "running")
	sessionID := readPTYSession(t, connection).Info.ID
	writeTerminalInput(t, s, "s:idle")
	waitForVisibleTerminalText(t, s, "No matches")
	writeTerminalInput(t, s, "\x15s:run id:missing")
	waitForVisibleTerminalText(t, s, "s:run id:missing", "No matches")
	writeTerminalInput(t, s, "\x15s:run id:"+sessionID)
	waitForVisibleTerminalText(t, s, sessionID[len("ses_"):], "❯ review now")
	writeTerminalInput(t, s, "\x1b[27u")
	waitForVisibleTerminalText(t, s, "also check tests", "ctrl+enter steer")
	writeTerminalInput(t, s, "\x1b[13;5u")
	waitForVisibleTerminalText(t, s, "steering  also check tests", "Ask flame")
	close(resume)
	waitForVisibleTerminalText(t, s, "All clear", "tab read")
	snapshot := readPTYSession(t, connection)
	if len(snapshot.Items.Runs) != 1 || snapshot.Items.Runs[0].ID != original.ID {
		t.Fatalf("steering replaced the original run %s: %v", original.ID, snapshot.Items.Runs)
	}
	quitInteractiveSession(t, s)
}

func TestInteractiveStopReturnsWhatTheAgentDidNotRead(t *testing.T) {
	hosted := startPTYRuntime(t, runtimefixture.StreamReply(t, make(chan struct{})))
	observer := observePTYRuntime(t, hosted.remote)
	link := breakConnection(t, &hosted)
	s := startTerminalPTY(t, hosted, ptytest.Size{Cols: 102, Rows: 26}, nil, "--notifications=false")
	waitForVisibleTerminalText(t, s, "Ask flame")
	writeTerminalInput(t, s, "review now\r")
	waitForVisibleTerminalText(t, s, "Inspecting", "ctrl+c stop")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	watch, err := observer.ObserveSession(ctx, readPTYSession(t, observer).Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	held, release := link.holdReply(t, "runs.steer")
	writeTerminalInput(t, s, "also check tests\x1b[13;5u")
	waitForHeldRequest(t, held)
	waitForVisibleTerminalText(t, s, "steering  also check tests", "Ask flame")
	view := waitForSessionUpdate(t, watch, func(view conversation.View) bool {
		return len(view.Items.Inputs) != 0
	})
	if len(view.Items.Inputs) != 1 || view.Items.Inputs[0].Delivery.Disposition != protocol.InputPending {
		t.Fatalf("steer before stopping = %+v", view.Items.Inputs)
	}
	writeTerminalInput(t, s, "\x03")
	waitForVisibleTerminalText(t, s, "Canceled")
	// The terminal has already seen the stopped Run and its unread input.
	// An unavailable lookup must not hold the draft behind the late receipt.
	link.holding.Store(&heldRequest{method: "inputs.get", arrived: make(chan struct{})})
	release()
	stopped := waitForVisibleTerminalText(t, s, "❯ also check tests", "Canceled", "enter send")
	if strings.Contains(strings.Join(stopped.Rows(), "\n"), "steering") {
		t.Fatal("the stopped run still appears to receive the message")
	}
	finished := readPTYSession(t, observer)
	if delivery, ok := finished.Delivery(view.Items.Inputs[0].Delivery.UserItemID); !ok || delivery.Disposition != protocol.InputNotApplied {
		t.Fatalf("steer after stopping = %+v", delivery)
	}
	if prompts := submittedUserTexts(finished); !slices.Equal(prompts, []string{"review now"}) {
		t.Fatalf("prompts after the stop = %q", prompts)
	}
	quitInteractiveSession(t, s)
}
