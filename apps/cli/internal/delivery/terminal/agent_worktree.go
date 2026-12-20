package terminal

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/oolong/ui/core/layout"
)

type worktreeChoice struct {
	label, detail string
	selectTarget  func()
}

type worktreeCreation struct {
	commandID  authoring.CommandID
	guard      authoring.ReplayGuard
	sourcePath string
	request    protocol.CreateTaskRequest
}

func (a *app) chooseAgentWorktree(d *agentDashboard) {
	b := a.sessions
	location := d.workspace
	if !b.tasks.application(sessionCenterOperation, func(ctx context.Context) (workspace.TaskCatalog, error) {
		return b.runtime.ListTaskWorktrees(ctx, location)
	}, func(catalog workspace.TaskCatalog, err error) {
		if !b.dashboardOpen() || b.pane.dashboard != d || d.workspace != location {
			return
		}
		if err != nil {
			b.catalogNotice(err.Error())
			return
		}
		if catalog.Source.ID == "" {
			b.catalogNotice("choose a Git workspace with ctrl+l first")
			return
		}
		a.showAgentWorktrees(d, catalog)
	}) {
		b.catalogNotice(sessionCenterOperation.busy().Error())
	}
}

func (a *app) showAgentWorktrees(d *agentDashboard, catalog workspace.TaskCatalog) {
	b := a.sessions
	source := catalog.Source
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
					sourcePath: source.Path, request: protocol.CreateTaskRequest{SourceID: source.ID, Revision: catalog.Revision, Base: "HEAD"},
				})
			})
		},
	}
	if pending := b.pendingWorktree; pending != nil && b.replayPolicy.SameStore(pending.guard) {
		create = worktreeChoice{
			label: "Resolve previous worktree creation", detail: pending.sourcePath,
			selectTarget: func() {
				a.confirm.ask("Pending worktree", "Check the original worktree request?", "Check", pending.sourcePath, func() {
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

		items = append(items, worktreeChoice{
			label: "Worktree · " + shortIdentity(task.ID) + " · " + task.BaseCommit, detail: task.Workspace.Path,
			selectTarget: func() { d.dispatchIn(task.Workspace.Path) },
		})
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
	location, target := d.workspace, d.target
	draft := d.editor.Controller().Text()
	retained := b.pendingWorktree != nil && b.pendingWorktree.commandID == creation.commandID
	if !b.tasks.application(sessionCenterOperation, func(ctx context.Context) (workspace.TaskDirectory, error) {
		mode, err := b.replayPolicy.Delivery(creation.guard, retained)
		if err != nil {
			return workspace.TaskDirectory{}, err
		}
		return b.runtime.CreateTaskWorktree(ctx, creation.commandID, creation.request, mode)
	}, func(task workspace.TaskDirectory, err error) {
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
		if !task.Workspace.IsAvailable() {
			b.catalogNotice("created worktree unavailable · " + task.Workspace.Path)
			return
		}
		if b.dashboardOpen() && b.pane.dashboard == d && location == d.workspace && target == d.target && draft == d.editor.Controller().Text() {
			d.dispatchIn(task.Workspace.Path)
		}
		b.catalogNotice("worktree ready · " + task.Workspace.Path)
	}) {
		b.catalogNotice(sessionCenterOperation.busy().Error())
		return
	}
	b.catalogNotice("creating worktree from HEAD…")
}
