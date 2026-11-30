package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
)

type localExtensions struct {
	host           *extensions.Host
	issues         []extensions.SourceIssue
	running        commandOperationRegistry
	tasks          taskRunner
	session        *sessionState
	localDirectory string
	status         *statusView

	notify          func(string)
	closed          func() bool
	commandsChanged func()
}

func (e *localExtensions) registerCommands(add func(owner string, descriptor extensions.CommandDescriptor, run func(string, func()), available func() extensions.CommandAvailability) error) {
	for _, contributed := range e.host.Commands() {
		command := contributed.Command
		pluginID := contributed.PluginID
		var available func() extensions.CommandAvailability
		if command.Available != nil {
			available = func() extensions.CommandAvailability {
				return command.Available(extensions.CommandRequest{
					Workspace: e.session.current.Workspace.Path, SessionID: e.session.current.ID,
					LocalDirectory: authoringDirectory(e.localDirectory, e.session.current.Workspace.Path),
				})
			}
		}
		if err := add(pluginID, command.Descriptor,
			func(argument string, accept func()) { e.executeCommand(pluginID, command, argument, accept) },
			available,
		); err != nil {
			e.notify(err.Error())
		}
	}
}

func unloadedPluginsNotice(results []extensions.LifecycleResult, issues []extensions.SourceIssue) string {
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
	affected, err := e.host.Affected(id)
	if err != nil {
		e.notify(err.Error())
		return
	}
	e.cancelPluginCommands(affected...)
	results, err := e.host.Reload(id)
	e.commandsChanged()
	if err != nil {
		e.notify(err.Error())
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
		e.notify("reloaded plugin " + id)
	case 1:
		e.notify(fmt.Sprintf("plugin %s · %s · %v", failed[0].PluginID, failed[0].Phase, failed[0].Err))
	default:
		e.notify(fmt.Sprintf("%d plugins did not reload · /plugins for details", len(failed)))
	}
}

func (e *localExtensions) UnloadPlugin(id string) {
	id = strings.TrimSpace(id)
	affected, err := e.host.Affected(id)
	if err != nil {
		e.notify(err.Error())
		return
	}
	e.cancelPluginCommands(affected...)
	err = e.host.Unload(id)
	e.commandsChanged()
	if err != nil {
		e.notify(err.Error())
		return
	}
	e.notify("unloaded plugin " + id)
}
