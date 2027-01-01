package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type worktreeChoice struct {
	label, detail string
	selectTarget  func()
}

func (a *app) chooseAgentWorktree(d *agentDashboard) {
	b := a.sessions
	location := d.workspace
	b.tasks.application(worktreeCatalogOperation, func(ctx context.Context) (workspace.TaskCatalog, error) {
		return b.runtime.ListTaskWorktrees(ctx, location)
	}, func(catalog workspace.TaskCatalog, err error) {
		if !b.dashboardOpen() || b.pane.dashboard != d || d.workspace != location {
			return
		}
		if err != nil {
			warnFailed(b, "list the worktrees", err)
			return
		}
		if catalog.Source.ID == "" {
			b.Warn("choose a Git workspace with ctrl+l first")
			return
		}
		a.showAgentWorktrees(d, catalog)
	})
}

func (a *app) showAgentWorktrees(d *agentDashboard, catalog workspace.TaskCatalog) {
	b := a.sessions
	source := catalog.Source
	create := worktreeChoice{
		label: "+ New worktree from HEAD", detail: source.Path,
		selectTarget: func() {
			content := source.Path + "\n\nThe detached checkout includes committed files only. Uncommitted changes stay in the source workspace."
			a.confirm.ask("Create a worktree from HEAD?", "Create", content, func() {
				b.createAgentWorktree(d, protocol.CreateTaskRequest{SourceID: source.ID, Revision: catalog.Revision, Base: "HEAD"})
			})
		},
	}
	items := []worktreeChoice{create, {
		label: "Source · " + workspaceName(source.Path), detail: source.Path,
		selectTarget: func() { d.dispatchIn(source.Path) },
	}}
	for _, task := range catalog.Tasks {
		items = append(items, worktreeChoice{
			label: "Worktree · " + shortIdentity(task.ID) + " · " + task.BaseCommit, detail: task.Workspace.Path,
			selectTarget: func() { d.dispatchIn(task.Workspace.Path) },
		})
	}
	b.worktrees = control.NewPickerDialog(control.PickerDialogConfig[worktreeChoice]{
		Stack: b.stack, Title: "Task worktrees", Verb: control.Always[worktreeChoice]("choose"),
		PickerConfig: control.PickerConfig[worktreeChoice]{
			Placeholder: "search worktrees",
			Label:       func(choice worktreeChoice) string { return choice.label },
			Detail:      func(choice worktreeChoice) string { return choice.detail },
			Choose:      func(choice worktreeChoice) { choice.selectTarget() },
		},
	})
	b.worktrees.Show(items)
}

func (b *sessionBrowser) createAgentWorktree(d *agentDashboard, request protocol.CreateTaskRequest) {
	location, target := d.workspace, d.target
	draft := d.editor.Controller().Text()
	if !b.tasks.announcing(b, "creating a worktree from HEAD").application(worktreeCreationOperation, func(ctx context.Context) (workspace.TaskDirectory, error) {
		return b.runtime.CreateTaskWorktree(ctx, request)
	}, func(task workspace.TaskDirectory, err error) {
		if err != nil {
			warnFailed(b, "create the worktree", err)
			return
		}
		if !task.Workspace.IsAvailable() {
			b.Warn("the new worktree cannot be opened: " + task.Workspace.Path)
			return
		}
		if b.dashboardOpen() && b.pane.dashboard == d && location == d.workspace && target == d.target && draft == d.editor.Controller().Text() {
			d.dispatchIn(task.Workspace.Path)
		}
		b.Tell("worktree ready · " + task.Workspace.Path)
	}) {
		b.Warn(worktreeCreationOperation.busy().Error())
	}
}
