package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"

	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

type screenHost struct {
	tasks  taskRunner
	reader *readerSurface
	notices
	confirm      func(question, action, content string, run func())
	session      *sessionState
	stack        *workspaceScene
	theme        kit.Theme
	clipboard    program.Clipboard
	replayPolicy mutation.ReplayPolicy
}

type screens struct {
	options          *runOptionScreens
	approvals        *approvalScreens
	inspection       *workspaceScreens
	goals            *goalScreens
	modelConfig      *modelConfigScreens
	usage            *usageScreens
	mcp              *mcpScreens
	skills           *skillScreens
	hooks            *hookScreens
	diagnosticTools  *diagnosticScreens
	authoringContext *agentDocumentScreens
	plugins          *pluginScreens
}

func (a *app) screenHost(replayPolicy mutation.ReplayPolicy) screenHost {
	return screenHost{
		tasks: a.tasks, reader: a.reader, notices: a.sessions,
		confirm: a.confirm.ask, session: &a.lifecycle.state,
		stack: a.stack, theme: a.transcript.theme,
		clipboard: a.loop.Clipboard(), replayPolicy: replayPolicy,
	}
}

func (a *app) buildScreens(cfg appConfig) {
	host := a.screenHost(cfg.replayPolicy)
	a.screens.options = &runOptionScreens{
		screenHost: host, service: a.runtime, options: &a.options, lifecycle: a.lifecycle,
		observing: a.runs.observing, displayOptions: a.displayOptions, presentOptions: a.presentOptions,
		catalog: &a.catalog, refreshModels: a.refreshModels,
		showProviders: func() { a.screens.modelConfig.ShowProviders() },
	}
	a.screens.options.buildModelPicker()
	a.screens.approvals = newApprovalScreens(host, a.runtime, a.runs.blocksAdmission)
	a.prompt.approvals = a.screens.approvals
	a.screens.inspection = &workspaceScreens{screenHost: host, service: a.runtime, names: a.names}
	a.screens.inspection.buildChangeList()
	a.screens.inspection.buildFileList()
	a.screens.inspection.buildMatchList()
	a.screens.goals = &goalScreens{screenHost: host, service: a.runtime, options: &a.options, header: a.header}
	a.screens.modelConfig = &modelConfigScreens{
		screenHost: host, service: a.runtime, catalog: &a.catalog,
		current: func() string { return a.displayOptions().Provider }, missing: a.missingProvider,
		changed: a.presentCatalog, refresh: a.refreshModels,
		offerModels: func(reason string) {
			a.screens.options.ChooseModel()
			a.screens.options.picker.dialog.tell(reason)
		},
	}
	a.screens.modelConfig.buildProviderPage()
	a.screens.usage = &usageScreens{screenHost: host, service: a.runtime}
	a.screens.mcp = &mcpScreens{
		screenHost: host, service: a.runtime, setApprovalRule: a.screens.approvals.setApprovalRule,
		pendingAuthorizationStarts: make(map[string]mcpAuthorizationStart),
	}
	a.screens.skills = &skillScreens{screenHost: host, service: a.runtime}
	a.screens.hooks = &hookScreens{screenHost: host, service: a.runtime}
	a.screens.diagnosticTools = &diagnosticScreens{screenHost: host, service: a.runtime}
	a.screens.plugins = &pluginScreens{screenHost: host, service: a.runtime, commands: &a.commands, workbench: a.workbench, views: cfg.pluginViews.Views, viewsChanged: func() {
		a.confirm.withdrawUnavailable()
		a.registerCommands()
	}}
	a.screens.authoringContext = &agentDocumentScreens{screenHost: host, service: a.runtime}
}
