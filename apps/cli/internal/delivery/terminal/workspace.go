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
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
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
	return reading.OneLine(path.Base(strings.ReplaceAll(reference, "\\", "/")))
}

const workspaceColumn = 22

func (a *app) buildWorkspacePicker() {
	a.workspaceChoices = control.NewPickerDialog(control.PickerDialogConfig[workspaceChoice]{
		Stack: a.stack, Title: "Workspaces", Verb: control.Always[workspaceChoice]("choose"),
		PickerConfig: control.PickerConfig[workspaceChoice]{
			Placeholder: "search recent workspaces", Column: workspaceColumn,
			Label: func(choice workspaceChoice) string { return workspaceName(choice.workspace.Path) },
			Detail: func(choice workspaceChoice) string {
				if !choice.available {
					return "missing" + format.Separator + choice.workspace.Path
				}
				return choice.workspace.Path
			},
			Aside: func(choice workspaceChoice) text.Line { return text.Line{{Text: choice.sessions}} },
			Indicator: func(choice workspaceChoice) text.Line {
				return chosenMark(a.stack.Theme, choice.current)
			},
			Choose: func(choice workspaceChoice) { a.lifecycle.chooseWorkspaceChoice(choice) },
		},
	})
}

func (l *sessionLifecycle) chooseWorkspaceChoice(choice workspaceChoice) {
	if !choice.available {
		l.sessions.Warn("the workspace is missing: " + choice.workspace.Path)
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
func hostPath(runtime RuntimeProfile, folder, typed string) (string, error) {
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
	location, err := hostPath(l.runtime, l.session.Workspace.Path, argument)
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
	started := a.tasks.session(workspaceQueryOperation, func(ctx context.Context) (workspace.Binding, error) {
		return a.runtime.Resolve(ctx, location)
	}, func(resolved workspace.Binding, err error) {
		if !a.sessions.dashboardOpen() || a.sessions.pane.dashboard != d {
			return
		}
		switch {
		case errors.Is(err, protocol.ErrWorkspaceUnavailable):
			d.notices.Warn(err.Error())
		case err != nil:
			warnFailed(d.notices, "find the workspace", err)
		case !resolved.IsAvailable():
			d.notices.Warn("the workspace is missing: " + location)
		case d.target != target || d.targetWorkspace() != root:
			d.notices.Warn("the chosen agent has changed, choose the workspace again")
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
	currentWorkspace := l.session.Workspace.Path
	var dashboard *agentDashboard
	if l.sessions.dashboardOpen() {
		dashboard = l.sessions.pane.dashboard
		currentWorkspace = dashboard.workspace
	}
	recentWorkspaces := l.workbench.Workspaces()
	l.tasks.announcing(l.sessions, "loading the workspaces").session(workspaceQueryOperation,
		func(ctx context.Context) ([]workspaceChoice, error) {
			known, err := l.runtime.ListWorkspaces(ctx)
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
				l.sessions.Tell("there are no known workspaces")
				return
			}
			l.sessions.Tell("")
			l.workspaceChoices.Show(choices)
		},
	)
}

func mergeWorkspaceChoices(
	known []protocol.Workspace,
	recent []workbench.Workspace,
	currentWorkspace string,
) []workspaceChoice {
	byPath := make(map[string]workspaceChoice, len(known)+len(recent))
	for _, entry := range known {
		bound := workspace.BindingOf(entry)
		lastOpened := time.Time{}
		if entry.LastActiveAt != nil {
			lastOpened = *entry.LastActiveAt
		}
		byPath[bound.Path] = workspaceChoice{
			workspace: workbench.Workspace{Path: bound.Path, LastOpened: lastOpened},
			current:   bound.Path == currentWorkspace,
			available: bound.IsAvailable(),
			sessions:  countedNoun(entry.SessionCount, "session"),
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
	directory, err := hostPath(l.runtime, l.session.Workspace.Path, typed)
	if err != nil {
		return err
	}
	if directory == l.session.Workspace.Path {
		l.status.Tell("the session is already in " + directory)
		return nil
	}
	target := l.session.Session()
	words := wording{doing: "relocating the session", done: "relocated the session", do: "relocate the session"}
	l.runSessionChange(words, editSession, func(ctx context.Context) (protocol.Session, error) {
		return l.runtime.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: target.ID, Version: target.Version, Workspace: &directory,
		})
	}, func(protocol.Session) error {
		l.status.Tell(words.done)
		return nil
	})
	return nil
}

func (l *sessionLifecycle) startSessionInWorkspace(directory string) {
	const create = "create a session"
	words := sessionChangeText{wording: wording{doing: "creating a session in " + directory, done: "created a session", do: create}, evident: true}
	if l.session.missing {
		words = sessionChangeText{wording: wording{doing: "this session is gone, creating another", done: "created another session", do: create}}
	}
	l.runSessionMutation(words, attachSession, func(ctx context.Context) (protocol.Session, error) {
		return l.runtime.CreateSession(ctx, directory)
	})
}
