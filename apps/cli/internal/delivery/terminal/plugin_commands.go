package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
)

type localExtensions struct {
	host           *extensions.Host
	issues         []error
	tasks          taskRunner
	session        *sessionState
	localDirectory string
	status         *statusView

	commandsChanged func()
}

func (e *localExtensions) registerCommands(catalog *commandCatalog) {
	for _, contributed := range e.host.Commands() {
		if err := catalog.add(contributed.PluginID, contributed.Command.Descriptor, "",
			func(argument string, accept func()) {
				e.executeCommand(contributed.PluginID, contributed.Command, argument, accept)
			},
			nil,
		); err != nil {
			e.status.warn(err.Error())
		}
	}
}

func unloadedPluginsNotice(results []extensions.LifecycleResult, issues []error) string {
	unloaded := len(issues)
	for _, result := range results {
		if result.Phase != extensions.PluginLoaded {
			unloaded++
		}
	}
	switch unloaded {
	case 0:
		return ""
	case 1:
		return "1 plugin did not load · /plugins for details"
	default:
		return fmt.Sprintf("%d plugins did not load · /plugins for details", unloaded)
	}
}

func (e *localExtensions) ReloadPlugin(id string) {
	id = strings.TrimSpace(id)
	reload := "reload the plugin " + id
	affected, err := e.host.Affected(id)
	if err != nil {
		warnFailed(e.status, reload, err)
		return
	}
	e.tasks.operations.CancelPluginCommands(affected)
	results, err := e.host.Reload(id)
	e.commandsChanged()
	if err != nil {
		warnFailed(e.status, reload, err)
		return
	}
	var failed []extensions.LifecycleResult
	for _, result := range results {
		if result.Err != nil {
			failed = append(failed, result)
		}
	}
	switch len(failed) {
	case 0:
		e.status.tell("reloaded the plugin " + id)
	case 1:
		warnFailed(e.status, "reload the plugin "+failed[0].PluginID, failed[0].Err)
	default:
		e.status.warn(fmt.Sprintf("%d plugins did not reload · /plugins for details", len(failed)))
	}
}

func (e *localExtensions) UnloadPlugin(id string) {
	id = strings.TrimSpace(id)
	unload := "unload the plugin " + id
	affected, err := e.host.Affected(id)
	if err != nil {
		warnFailed(e.status, unload, err)
		return
	}
	e.tasks.operations.CancelPluginCommands(affected)
	err = e.host.Unload(id)
	e.commandsChanged()
	if err != nil {
		warnFailed(e.status, unload, err)
		return
	}
	e.status.tell("unloaded the plugin " + id)
}
