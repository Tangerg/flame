package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

type screenHost struct {
	tasks  taskRunner
	reader *readerSurface
	control.Notices
	confirm   func(question, action, content string, run func())
	session   *sessionState
	stack     *control.Stack
	theme     kit.Theme
	clipboard program.Clipboard
}

type screens struct {
	options     *runOptionScreens
	approvals   *approvalScreens
	inspection  *workspaceScreens
	goals       *goalScreens
	modelConfig *modelConfigScreens
	usage       *usageScreens
	context     *contextScreens
	mcp         *mcpScreens
	skills      *skillScreens
	hooks       *hookScreens
	tools       *toolScreens
	plugins     *pluginScreens
}

func (a *app) screenHost() screenHost {
	return screenHost{
		tasks: a.tasks, reader: a.reader, Notices: a.sessions,
		confirm: a.confirm.ask, session: a.session,
		stack: a.stack, theme: a.transcript.Theme,
		clipboard: a.loop.Clipboard(),
	}
}

func (a *app) buildScreens(cfg appConfig) {
	host := a.screenHost()
	a.screens.options = &runOptionScreens{
		screenHost: host, service: a.runtime, options: &a.options, lifecycle: a.lifecycle,
		observing: a.runs.observing, displayOptions: a.displayOptions, refreshSessionModel: a.refreshSessionModel,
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
	a.screens.goals = &goalScreens{screenHost: host, service: a.runtime, options: &a.options}
	a.screens.modelConfig = &modelConfigScreens{
		screenHost: host, service: a.runtime, catalog: &a.catalog,
		current: func() string { return a.displayOptions().Provider }, missing: a.missingProvider,
		changed: a.presentCatalog, refresh: a.refreshModels,
		offerModels: func(reason string) {
			a.screens.options.ChooseModel()
			a.screens.options.picker.Dialog.Tell(reason)
		},
	}
	a.screens.modelConfig.buildProviderPage()
	a.screens.usage = &usageScreens{screenHost: host, service: a.runtime}
	a.screens.context = &contextScreens{screenHost: host, service: a.runtime}
	a.screens.mcp = &mcpScreens{screenHost: host, service: a.runtime}
	a.screens.skills = &skillScreens{screenHost: host, service: a.runtime, offeredChanged: a.registerCommands}
	a.screens.hooks = &hookScreens{screenHost: host, service: a.runtime}
	a.screens.tools = &toolScreens{screenHost: host, service: a.runtime, setApprovalRule: a.screens.approvals.setApprovalRule}
	a.screens.plugins = &pluginScreens{screenHost: host, service: a.runtime, commands: &a.commands, views: cfg.pluginViews.Views, viewsChanged: func() {
		a.confirm.withdrawUnavailable()
		a.registerCommands()
	}}
}
