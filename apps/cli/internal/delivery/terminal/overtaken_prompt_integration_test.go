package terminal

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestEditedPromptOvertakenByAnotherClientGoesOutAfterThatRun(t *testing.T) {
	const theirs, wording = "written by another client", "the edited follow-up"
	provider, _ := runtimefixture.HoldModelCall(t)
	sending, overtaken := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(overtaken) })
	t.Cleanup(release)
	var reached atomic.Bool
	connection, session := terminalProxy(t, provider, func(next http.Handler, w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Method") == "runs.start" && reached.CompareAndSwap(false, true) {
			close(sending)
			select {
			case <-overtaken:
			case <-req.Context().Done():
				return
			}
		}
		next.ServeHTTP(w, req)
	})
	directory := t.TempDir()
	seedEditedPrompt(t, directory, session.ID, wording)

	config := sessionNavigationConfig(connection, session)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, _, _ := runUIFromConfig(t, config)
	host.Shows(t, "1 queued")
	if !host.Press(input.Enter) {
		t.Fatal("terminal refused to send the waiting prompt")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	select {
	case <-sending:
	case <-ctx.Done():
		t.Fatal("the waiting prompt did not leave the terminal")
	}

	target, err := connection.PrepareStart(ctx, authoring.Destination{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := connection.StartRun(authoring.StartRun{
		Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: theirs}},
	}).Begin(ctx, connection.NewCommand())
	if err != nil {
		t.Fatal(err)
	}
	release()
	host.Shows(t, theirs)
	host.Shows(t, "1 queued")

	if _, err := connection.CancelRun(ctx, protocol.CancelRunRequest{SessionKey: session.Key(), RunID: admitted.RootRunID, Reason: "the other client changed its mind"}); err != nil {
		t.Fatal(err)
	}
	waitForTerminalState(t, ctx, "the overtaken prompt", func() (bool, error) {
		snapshot, err := connection.GetSession(ctx, session.ID)
		if err != nil {
			return false, err
		}
		var sent []string
		for _, block := range snapshot.Transcript() {
			if block.Kind == conversation.BlockUser {
				sent = append(sent, block.Text)
			}
		}
		return len(sent) == 2 && sent[0] == theirs && sent[1] == wording, nil
	})
}

func seedEditedPrompt(t *testing.T, directory, sessionID, wording string) {
	t.Helper()
	store, err := persistentTestWorkbench(directory)()
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := store.Queue().Enqueue(sessionID, authoring.Message{Text: "the first wording"}, authoring.RunOptions{}, workbench.BehindWaiting)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Queue().Update(sessionID, prompt, authoring.Message{Text: wording}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}
