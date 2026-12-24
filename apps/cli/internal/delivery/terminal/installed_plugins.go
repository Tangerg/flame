package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/pluginview"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (p *pluginScreens) checkCommand(args string) error {
	request := strings.Fields(args)
	if len(request) != 2 || request[0] != "check" {
		return fmt.Errorf("usage: /plugins check <command-id>")
	}
	key := request[1]
	if !p.tasks.application(pluginViewOperation,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, p.workbench.CheckInstalledCommand(ctx, p.service, key, p.replayPolicy)
		},
		func(_ struct{}, err error) {
			if err != nil {
				p.message("plugin command " + key + " · " + err.Error())
				return
			}
			p.message("confirmed original plugin command " + key)
			p.reader.reload()
		},
	) {
		return pluginViewOperation.busy()
	}
	return nil
}

func (p *pluginScreens) ShowPlugins(local *localExtensions, runtimeAvailable bool) {
	p.reader.show(&readerQuery{
		status: "loading plugins", follows: followsTopic(protocol.TopicPlugins),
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
			if err != nil {
				sections = append(sections, toolSection{Title: "Runtime packages unavailable", Text: err.Error()})
			} else {
				sections = append(sections, runtimePluginSections(installations)...)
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

func runtimePluginSections(installations []pluginview.Package) []toolSection {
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
		case installation.Realization != protocol.PluginRealizationAvailable:
			state = string(installation.Realization)
		case installation.Presentation != protocol.PluginPresentationAdmitted:
			state = "interface " + string(installation.Presentation)
		}
		if installation.Staged != nil {
			state += ", update ready"
		}
		var problems []string
		for _, backend := range installation.UnavailableBackends {
			problems = append(problems, backend+" is unavailable")
		}
		if installation.Problem != nil {
			problems = append(problems, installation.Problem.Error())
		}
		for _, diagnostic := range installation.Release.Diagnostics {
			component := string(diagnostic.Kind)
			if diagnostic.ComponentID != "" {
				component += "/" + diagnostic.ComponentID
			}
			problems = append(problems, component+" "+string(diagnostic.Code))
		}
		table.rows = append(table.rows, []string{selected.Name, selected.PackageVersion, state, strings.Join(problems, "; ")})
	}
	return []toolSection{table.section("")}
}
