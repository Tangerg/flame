package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestWorkspaceSubscriptionSurvivesConcurrentWrites(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	root := cfg.defaultWorkspacePath
	const active, next = "being-written", "after-save"
	file, err := os.Create(filepath.Join(root, active))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Truncate(1 << 20); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	_, events, err := r.api.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{
		Topics:  []protocol.RuntimeTopic{protocol.TopicFilesChanged},
		Watches: []protocol.WatchSpec{{WatchID: "save", Workspace: protocol.WorkspaceRef{Path: root}, Paths: []string{active, next}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	writing, stop := context.WithCancel(ctx)
	finished := make(chan error, 1)
	go func() {
		for n := byte(1); writing.Err() == nil; n++ {
			if _, err := file.WriteAt([]byte{n}, 0); err != nil {
				finished <- err
				cancel()
				return
			}
		}
		finished <- nil
	}()
	defer func() {
		stop()
		if err := <-finished; err != nil {
			t.Error(err)
		}
	}()
	saved := false
	for event, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		if event.Type != protocol.RuntimeFilesChanged || event.WatchID != "save" {
			continue
		}
		if saved && slices.Contains(event.Paths, next) {
			return
		}
		if !saved && slices.Contains(event.Paths, active) {
			stop()
			saved = true
			if err := os.WriteFile(filepath.Join(root, next), []byte("second edit"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Fatal("the workspace subscription ended before the second edit")
}
