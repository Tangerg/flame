package terminal

import (
	"context"
	"errors"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
)

type workspaceChoice struct {
	workspace workbench.Workspace
	current   bool
	available bool
	sessions  string
}

func workspaceName(reference string) string {
	return statusLineText(path.Base(strings.ReplaceAll(reference, "\\", "/")))
}

const workspaceColumn = 22

func (a *app) buildWorkspacePicker() {
	a.workspaceChoices = newPickerDialog(pickerDialogConfig[workspaceChoice]{
		stack: a.stack, title: "Workspaces", verb: always[workspaceChoice]("choose"),
		pickerConfig: pickerConfig[workspaceChoice]{
			placeholder: "search recent workspaces", column: workspaceColumn,
			label: func(choice workspaceChoice) string { return workspaceName(choice.workspace.Path) },
			detail: func(choice workspaceChoice) string {
				if !choice.available {
					return "missing" + format.Separator + choice.workspace.Path
				}
				return choice.workspace.Path
			},
			aside: func(choice workspaceChoice) text.Line { return text.Line{{Text: choice.sessions}} },
			indicator: func(choice workspaceChoice) text.Line {
				return chosenMark(a.stack.theme, choice.current)
			},
			choose: func(choice workspaceChoice) { a.lifecycle.chooseWorkspaceChoice(choice) },
		},
	})
}

func (l *sessionLifecycle) chooseWorkspaceChoice(choice workspaceChoice) {
	if !choice.available {
		l.sessions.catalogNotice("workspace is no longer available · " + choice.workspace.Path)
		return
	}
	if l.sessions.dashboardOpen() {
		l.sessions.pane.dashboard.dispatchIn(choice.workspace.Path)
		return
	}
	l.startSessionInWorkspace(choice.workspace.Path)
}

func (l *sessionLifecycle) chooseWorkspace(argument string) error {
	if strings.TrimSpace(argument) != "" {
		l.startSessionInWorkspace(argument)
		return nil
	}
	l.loadWorkspaceChoices()
	return nil
}

func (a *app) chooseAgentWorkspace(d *agentDashboard, location string) error {
	if location == "" {
		d.chooseWorkspace()
		return nil
	}
	target := d.target
	root := d.targetWorkspace()
	// The Runtime can use a different path syntax from the terminal host.
	slashed := strings.ReplaceAll(location, "\\", "/")
	drivePath := len(slashed) >= 3 && slashed[1:3] == ":/"
	if !path.IsAbs(slashed) && !drivePath {
		location = strings.TrimRight(root, "/\\") + "/" + location
	}
	started := a.tasks.session(workspaceQueryOperation, func(ctx context.Context) (workspace.Workspace, error) {
		return a.runtime.Resolve(ctx, location)
	}, func(resolved workspace.Workspace, err error) {
		if !a.sessions.dashboardOpen() || a.sessions.pane.dashboard != d {
			return
		}
		switch {
		case errors.Is(err, protocol.ErrWorkspaceUnavailable), err == nil && !resolved.IsAvailable():
			d.notice("workspace unavailable · " + location)
		case err != nil:
			d.notice("could not resolve workspace: " + err.Error())
		case d.target != target || d.targetWorkspace() != root:
			d.notice("agent selection changed · choose the workspace again")
		default:
			d.dispatchIn(resolved.Path)
		}
	})
	if !started {
		return workspaceQueryOperation.busy()
	}
	return nil
}

func (l *sessionLifecycle) loadWorkspaceChoices() {
	l.status.notify("loading runtime workspaces")
	currentWorkspace := l.state.current.Workspace.Path
	var dashboard *agentDashboard
	if l.sessions.dashboardOpen() {
		dashboard = l.sessions.pane.dashboard
		currentWorkspace = dashboard.workspace
	}
	recentWorkspaces := l.workbench.Workspaces()
	l.tasks.session(workspaceQueryOperation,
		func(ctx context.Context) ([]workspaceChoice, error) {
			known, err := l.runtime.List(ctx)
			if err != nil {
				return nil, err
			}
			return mergeWorkspaceChoices(known, recentWorkspaces, currentWorkspace), nil
		},
		func(choices []workspaceChoice, err error) {
			if dashboard != nil && (!l.sessions.dashboardOpen() || l.sessions.pane.dashboard != dashboard) {
				return
			}
			if err != nil {
				l.sessions.catalogNotice("could not load workspaces: " + err.Error())
				return
			}
			if len(choices) == 0 {
				l.sessions.catalogNotice("there are no known workspaces")
				return
			}
			l.workspaceChoices.show(choices)
		},
	)
}

func mergeWorkspaceChoices(
	known []workspace.Summary,
	recent []workbench.Workspace,
	currentWorkspace string,
) []workspaceChoice {
	byPath := make(map[string]workspaceChoice, len(known)+len(recent))
	for _, summary := range known {
		lastOpened := time.Time{}
		if summary.LastActive != nil {
			lastOpened = *summary.LastActive
		}
		byPath[summary.Workspace.Path] = workspaceChoice{
			workspace: workbench.Workspace{Path: summary.Workspace.Path, LastOpened: lastOpened},
			current:   summary.Workspace.Path == currentWorkspace,
			available: summary.Workspace.IsAvailable(),
			sessions:  countedNoun(summary.Sessions, "session"),
		}
	}
	for _, remembered := range recent {
		if _, exists := byPath[remembered.Path]; exists {
			continue
		}
		byPath[remembered.Path] = workspaceChoice{
			workspace: remembered, current: remembered.Path == currentWorkspace, available: true,
		}
	}
	choices := make([]workspaceChoice, 0, len(byPath))
	for _, choice := range byPath {
		choices = append(choices, choice)
	}
	sort.Slice(choices, func(left, right int) bool {
		if choices[left].current != choices[right].current {
			return choices[left].current
		}
		return choices[left].workspace.LastOpened.After(choices[right].workspace.LastOpened)
	})
	return choices
}

func (l *sessionLifecycle) RelocateSession(path string) error {
	if err := l.root.requireRuntimeFeature(protocol.FeatureRelocate); err != nil {
		return err
	}
	if path == l.state.current.Workspace.Path {
		l.root.message("session already uses " + path)
		return nil
	}
	target := l.state.current
	text := sessionChangeText{working: "relocating session", committed: "relocated session"}
	l.runSessionMutation(text, readCommittedSession, func(ctx context.Context) (sessionMutationResult, error) {
		updated, err := l.runtime.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: target.ID, Workspace: &path, Version: target.Version,
		})
		return sessionMutationResult{session: updated}, err
	})
	return nil
}

func (l *sessionLifecycle) startSessionInWorkspace(workspace string) {
	text := sessionChangeText{working: "creating session in " + workspace, committed: "created session", evident: true}
	if l.state.freshness == sessionMissing {
		text = sessionChangeText{working: "current session missing · creating a replacement", committed: "created replacement session"}
	}
	l.runSessionMutation(text, openCreatedSession, func(ctx context.Context) (sessionMutationResult, error) {
		created, err := l.runtime.CreateSession(ctx, workspace)
		return sessionMutationResult{session: created}, err
	})
}
