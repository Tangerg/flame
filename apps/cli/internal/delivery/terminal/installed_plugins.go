package terminal

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (p *pluginScreens) checkCommand(args string) error {
	request := strings.Fields(args)
	if len(request) != 2 || request[0] != "check" {
		return errCommandUsage
	}
	key := request[1]
	if !p.tasks.application(pluginViewOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, p.workbench.CheckInstalledCommand(ctx, p.service, key, p.replayPolicy)
		},
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(p, "check the plugin command "+key, err)
				return
			}
			p.tell("confirmed the plugin command " + key)
			p.reader.reload()
		},
	) {
		return pluginViewOperation.busy()
	}
	return nil
}

const pluginRestartCommand = "plugin-restart"

func (p *pluginScreens) RestartPlugin(argument string) error {
	name := strings.TrimSpace(argument)
	named := "the plugin " + name
	if !p.tasks.announcing(p, "restarting "+named).admissionMutation(pluginRestartOperation,
		func(ctx context.Context) (struct{}, error) {
			installed, err := p.service.ListPlugins(ctx)
			if err != nil {
				return struct{}{}, err
			}
			plugin, err := pluginview.Named(installed, name)
			if err != nil {
				return struct{}{}, err
			}
			_, err = p.service.RestartBackend(ctx, protocol.RestartBackendRequest{InstallationID: plugin.ID})
			return struct{}{}, err
		},
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(p, "restart "+named, err)
				return
			}
			p.tell(named + " is restarting")
		},
	) {
		return pluginRestartOperation.busy()
	}
	return nil
}

func (p *pluginScreens) ShowPlugins(local *localExtensions, runtimeAvailable bool) {
	p.reader.show(&readerQuery{
		subject: "the plugins", follows: followsTopic(protocol.TopicPlugins, protocol.TopicBackends),
		read: func(ctx context.Context) (readerDocument, error) {
			sections := localPluginSections(local)
			if p.workbench != nil {
				for _, pending := range p.workbench.PendingInstalledCommands() {
					sections = append(sections, toolSection{Title: "Unconfirmed · " + pending.Binding.Operation, Style: toolSectionCode, Text: pending.Slot + "\n/plugins check " + string(pending.CommandID)})
				}
			}
			if !runtimeAvailable {
				sections = append(sections, toolSection{Title: "Runtime packages", Text: "Plugin management is unavailable on this Runtime."})
				return readerDocument{Title: "Plugins", Sections: sections}, nil
			}
			installations, err := pluginview.Packages(ctx, p.service)
			var programs []protocol.BackendStatus
			if err == nil {
				programs, err = p.service.ListBackends(ctx)
			}
			if err != nil {
				sections = append(sections, toolSection{Title: "Runtime packages unavailable", Text: err.Error()})
			} else {
				sections = append(sections, runtimePluginSections(installations, programs)...)
			}
			return readerDocument{Title: "Plugins", Sections: sections}, nil
		},
	})
}

func localPluginSections(local *localExtensions) []toolSection {
	statuses := local.host.Statuses()
	var lines []string
	for _, status := range statuses {
		line := fmt.Sprintf("%-8s %s", status.Phase, status.ID)
		if status.Version != "" {
			line += "@" + status.Version
		}
		if len(status.Requires) != 0 {
			line += " · requires " + strings.Join(status.Requires, ", ")
		}
		if status.Detail != "" {
			line += format.Separator + status.Detail
		}
		lines = append(lines, line, "  "+status.Source)
	}
	for _, issue := range local.issues {
		lines = append(lines, fmt.Sprintf("failed   source:sideload · %v", issue))
	}
	if len(lines) == 0 {
		return nil
	}
	return []toolSection{{Title: "Local CLI packages", Style: toolSectionCode, Text: strings.Join(lines, "\n")}}
}

// pluginFault says why a plugin cannot do its work, and which command helps.
func pluginFault(plugin protocol.PluginInstallation, programs []protocol.BackendStatus) string {
	switch {
	case plugin.Realization == protocol.PluginRealizationUnavailable:
		return "its files failed verification"
	case plugin.Realization == protocol.PluginRealizationUnsupported:
		return "its program cannot run on this system"
	case slices.Contains(programs, protocol.BackendStatus{InstallationID: plugin.ID, State: protocol.BackendFailed}):
		return "its program is not running, plugins.log has the reason.\n/" + pluginRestartCommand + " " + plugin.Selected.Name + " starts it again"
	}
	return ""
}

func runtimePluginSections(installations []pluginview.Package, programs []protocol.BackendStatus) []toolSection {
	if len(installations) == 0 {
		return []toolSection{{Title: "Runtime packages", Text: "No packages installed on Runtime."}}
	}
	table := factTable{columns: []factColumn{{title: "Runtime package"}, {title: "Version"}, {title: "State"}, {title: "Problem"}}}
	for _, installation := range installations {
		selected := installation.Selected
		state := "on"
		switch {
		case !installation.Enabled:
			state = "off"
		case installation.Presentation != protocol.PluginPresentationAdmitted:
			state = "interface " + string(installation.Presentation)
		}
		if installation.Staged != nil {
			state += ", update ready"
		}
		var problems []string
		if fault := pluginFault(installation.PluginInstallation, programs); fault != "" {
			problems = append(problems, fault)
		}
		if installation.Problem != nil {
			problems = append(problems, installation.Problem.Error())
		}
		problems = append(problems, omittedParts(installation.Release.Omissions)...)
		table.rows = append(table.rows, []string{selected.Name, selected.PackageVersion, state, strings.Join(problems, "; ")})
	}
	return []toolSection{table.section("")}
}

func omittedParts(omitted protocol.ReleaseOmissions) []string {
	var parts []string
	if len(omitted.Fields) != 0 {
		parts = append(parts, "plugin.json has unknown fields: "+strings.Join(omitted.Fields, ", "))
	}
	for _, skill := range omitted.Skills {
		parts = append(parts, "the Skill "+skill.Name+" is left out: "+skill.Reason)
	}
	return parts
}
