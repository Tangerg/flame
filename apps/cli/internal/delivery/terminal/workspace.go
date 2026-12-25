package terminal

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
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
		l.sessions.warn("the workspace is missing: " + choice.workspace.Path)
		return
	}
	if l.sessions.dashboardOpen() {
		l.sessions.pane.dashboard.dispatchIn(choice.workspace.Path)
		return
	}
	l.startSessionInWorkspace(choice.workspace.Path)
}

// hostPath reads the path of a folder that the user typed while looking at
// another one. A Runtime elsewhere can use a different path syntax.
func hostPath(runtime Runtime, folder, typed string) (string, error) {
	if runtime.OnThisMachine() {
		expanded, err := localfile.ExpandHome(typed)
		if err != nil || filepath.IsAbs(expanded) {
			return expanded, err
		}
		return filepath.Join(folder, expanded), nil
	}
	slashed := strings.ReplaceAll(typed, "\\", "/")
	drivePath := len(slashed) >= 3 && slashed[1:3] == ":/"
	if path.IsAbs(slashed) || drivePath {
		return typed, nil
	}
	return strings.TrimRight(folder, "/\\") + "/" + typed, nil
}

func (l *sessionLifecycle) chooseWorkspace(argument string) error {
	if strings.TrimSpace(argument) == "" {
		l.loadWorkspaceChoices()
		return nil
	}
	location, err := hostPath(l.runtime, l.state.current.Workspace.Path, argument)
	if err != nil {
		return err
	}
	l.startSessionInWorkspace(location)
	return nil
}

func (a *app) chooseAgentWorkspace(d *agentDashboard, location string) error {
	if location == "" {
		d.chooseWorkspace()
		return nil
	}
	target := d.target
	root := d.targetWorkspace()
	location, err := hostPath(a.runtime, root, location)
	if err != nil {
		return err
	}
	started := a.tasks.session(workspaceQueryOperation, func(ctx context.Context) (workspace.Workspace, error) {
		return a.runtime.Resolve(ctx, location)
	}, func(resolved workspace.Workspace, err error) {
		if !a.sessions.dashboardOpen() || a.sessions.pane.dashboard != d {
			return
		}
		switch {
		case errors.Is(err, protocol.ErrWorkspaceUnavailable):
			d.notices.warn(err.Error())
		case err != nil:
			warnFailed(d.notices, "find the workspace", err)
		case !resolved.IsAvailable():
			d.notices.warn("the workspace is missing: " + location)
		case d.target != target || d.targetWorkspace() != root:
			d.notices.warn("the chosen agent has changed, choose the workspace again")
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
	currentWorkspace := l.state.current.Workspace.Path
	var dashboard *agentDashboard
	if l.sessions.dashboardOpen() {
		dashboard = l.sessions.pane.dashboard
		currentWorkspace = dashboard.workspace
	}
	recentWorkspaces := l.workbench.Workspaces()
	l.tasks.announcing(l.sessions, "loading the workspaces").session(workspaceQueryOperation,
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
				warnFailed(l.sessions, "load the workspaces", err)
				return
			}
			if len(choices) == 0 {
				l.sessions.tell("there are no known workspaces")
				return
			}
			l.sessions.tell("")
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

func (l *sessionLifecycle) RelocateSession(typed string) error {
	if err := l.root.requireRuntimeFeature(protocol.FeatureRelocate); err != nil {
		return err
	}
	path, err := hostPath(l.runtime, l.state.current.Workspace.Path, typed)
	if err != nil {
		return err
	}
	if path == l.state.current.Workspace.Path {
		l.status.tell("the session is already in " + path)
		return nil
	}
	target := l.state.current
	text := wording{doing: "relocating the session", done: "relocated the session", do: "relocate the session"}
	l.runSessionMutation(sessionChangeText{wording: text}, readCommittedSession, func(ctx context.Context) (sessionMutationResult, error) {
		updated, err := l.runtime.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: target.ID, Workspace: &path, Version: target.Version,
		})
		return sessionMutationResult{session: updated}, err
	})
	return nil
}

func (l *sessionLifecycle) startSessionInWorkspace(workspace string) {
	const create = "create a session"
	text := sessionChangeText{wording: wording{doing: "creating a session in " + workspace, done: "created a session", do: create}, evident: true}
	if l.state.freshness == sessionMissing {
		text = sessionChangeText{wording: wording{doing: "this session is gone, creating another", done: "created another session", do: create}}
	}
	l.runSessionMutation(text, openCreatedSession, func(ctx context.Context) (sessionMutationResult, error) {
		created, err := l.runtime.CreateSession(ctx, workspace)
		return sessionMutationResult{session: created}, err
	})
}
