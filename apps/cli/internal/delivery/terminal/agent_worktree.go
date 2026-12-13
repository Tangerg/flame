package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/layout"
)

type worktreeChoice struct {
	label, detail string
	selectTarget  func()
}

type worktreeCreation struct {
	commandID authoring.CommandID
	guard     authoring.ReplayGuard
	request   protocol.CreateTaskWorktreeRequest
}

func (a *app) chooseAgentWorktree(d *agentDashboard) {
	b := a.sessions
	workspace := d.workspace
	if !b.tasks.application(sessionCenterOperation, func(ctx context.Context) (protocol.TaskWorktreeCatalog, error) {
		return b.runtime.ListTaskWorktrees(ctx, workspace)
	}, func(catalog protocol.TaskWorktreeCatalog, err error) {
		if !b.dashboardOpen() || b.pane.dashboard != d || d.workspace != workspace {
			return
		}
		if err != nil {
			b.catalogNotice(err.Error())
			return
		}
		if catalog.Source == nil {
			b.catalogNotice("choose a Git workspace with ctrl+l first")
			return
		}
		a.showAgentWorktrees(d, catalog)
	}) {
		b.catalogNotice(sessionCenterOperation.busy().Error())
	}
}

func (a *app) showAgentWorktrees(d *agentDashboard, catalog protocol.TaskWorktreeCatalog) {
	b := a.sessions
	source := *catalog.Source
	create := worktreeChoice{
		label: "+ New worktree from HEAD", detail: source.Path,
		selectTarget: func() {
			content := source.Path + "\n\nThe detached checkout includes committed files only. Uncommitted changes stay in the source workspace."
			a.confirm.ask("New worktree", "Create a worktree from HEAD?", "Create", content, func() {
				guard, err := b.replayPolicy.NewGuard()
				if err != nil {
					b.catalogNotice(err.Error())
					return
				}
				b.createAgentWorktree(d, worktreeCreation{
					commandID: mutation.NewCommandID(), guard: guard,
					request: protocol.CreateTaskWorktreeRequest{Source: source, Base: "HEAD"},
				})
			})
		},
	}
	if pending := b.pendingWorktree; pending != nil && b.replayPolicy.Replayable(pending.guard) {
		create = worktreeChoice{
			label: "Resolve previous worktree creation", detail: pending.request.Source.Path,
			selectTarget: func() {
				a.confirm.ask("Pending worktree", "Retry the same creation request?", "Retry", pending.request.Source.Path, func() {
					b.createAgentWorktree(d, *pending)
				})
			},
		}
	}
	items := []worktreeChoice{create, {
		label: "Source · " + workspaceName(source.Path), detail: source.Path,
		selectTarget: func() { d.dispatchIn(source.Path) },
	}}
	for _, task := range catalog.Tasks {
		if task.Available && task.Source.Path == source.Path {
			items = append(items, worktreeChoice{
				label: "Worktree · " + shortIdentity(task.ID) + " · " + task.Base, detail: task.Workspace.Path,
				selectTarget: func() { d.dispatchIn(task.Workspace.Path) },
			})
		}
	}
	b.worktrees = newPickerDialog(pickerDialogConfig[worktreeChoice]{
		stack: b.stack, theme: b.theme, glyphs: b.glyphs, title: "Task worktrees", search: "search worktrees",
		where:  layout.Placement{Width: wideDialogWidth, Height: tallDialogHeight},
		label:  func(choice worktreeChoice) string { return choice.label },
		detail: func(choice worktreeChoice) string { return choice.detail },
		choose: func(choice worktreeChoice) { choice.selectTarget() },
	})
	b.worktrees.show(items)
}

func (b *sessionBrowser) createAgentWorktree(d *agentDashboard, creation worktreeCreation) {
	workspace, target := d.workspace, d.target
	draft := d.editor.Controller().Text()
	if !b.tasks.application(sessionCenterOperation, func(ctx context.Context) (protocol.TaskWorktree, error) {
		return mutation.Submit(ctx, b.replayPolicy, creation.guard, func(ctx context.Context) (protocol.TaskWorktree, error) {
			return b.runtime.CreateTaskWorktree(ctx, creation.commandID, creation.request)
		})
	}, func(task protocol.TaskWorktree, err error) {
		b.pendingWorktree = nil
		if mutation.OutcomeUnknown(err) {
			b.pendingWorktree = &creation
			b.catalogNotice("worktree creation unconfirmed · ctrl+w to review · " + err.Error())
			return
		}
		if err != nil {
			b.catalogNotice(err.Error())
			return
		}
		if !task.Available {
			b.catalogNotice("created worktree unavailable · " + task.Workspace.Path)
			return
		}
		if b.dashboardOpen() && b.pane.dashboard == d && workspace == d.workspace && target == d.target && draft == d.editor.Controller().Text() {
			d.dispatchIn(task.Workspace.Path)
		}
		b.catalogNotice("worktree ready · " + task.Workspace.Path)
	}) {
		b.catalogNotice(sessionCenterOperation.busy().Error())
		return
	}
	b.catalogNotice("creating worktree from HEAD…")
}
