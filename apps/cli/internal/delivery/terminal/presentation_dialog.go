package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/kit"
)

type presentationDialog struct {
	dialog    *kit.Dialog
	workspace *workspaceScene
}

func newPresentationDialog(workspace *workspaceScene, config kit.DialogConfig) *presentationDialog {
	p := &presentationDialog{workspace: workspace}
	config.Behavior.Preview = workspace.preview
	dismissed := config.Behavior.Dismissed
	config.Behavior.Dismissed = func() {
		workspace.Dismiss(p.dialog.Element())
		if dismissed != nil {
			dismissed()
		}
	}
	p.dialog = kit.NewDialog(config)
	return p
}

func (p *presentationDialog) Show() {
	if p == nil || p.dialog == nil {
		return
	}
	p.dialog.Controller().Show()
	p.workspace.Show(p.dialog.Element())
}

func (p *presentationDialog) Dismiss() {
	if p != nil && p.dialog != nil {
		p.dialog.Controller().Dismiss()
	}
}

func (p *presentationDialog) Open() bool {
	return p != nil && p.dialog != nil && p.dialog.Controller().Open()
}

func (p *presentationDialog) foreground() bool {
	if !p.Open() {
		return false
	}
	top, ok := p.workspace.Top()
	return ok && top == p.dialog.Element()
}

func (p *presentationDialog) Controller() *base.Dialog {
	if p == nil || p.dialog == nil {
		return nil
	}
	return p.dialog.Controller()
}
