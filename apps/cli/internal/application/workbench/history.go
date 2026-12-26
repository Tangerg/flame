package workbench

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
)

const (
	maxHistoryPrompts   = 1000
	maxHistoryBytes     = 16 << 20
	maxRecentWorkspaces = 50
)

// History returns the prompts that all sessions share, the newest last.
func (s *Store) History() []authoring.Message {
	return s.read(func() []authoring.Message {
		prompts := make([]authoring.Message, len(s.history.keys))
		for i, key := range s.history.keys {
			prompts[i] = s.history.rows[key]
		}
		return prompts
	})
}

// LastPrompt is the newest entry of the history.
func (s *Store) LastPrompt() (authoring.Message, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastPrompt()
}

func (s *Store) lastPrompt() (authoring.Message, bool) {
	if len(s.history.keys) == 0 {
		return authoring.Message{}, false
	}
	return s.history.rows[s.history.keys[len(s.history.keys)-1]], true
}

func (s *Store) MoveDraftToHistory(sessionID string, message authoring.Message) error {
	return s.update(func(c *change) error {
		s.drafts.remove(c, sessionID)
		return s.remember(c, message)
	})
}

// remember lets go of the oldest prompts, but never of the new one.
func (s *Store) remember(c *change, prompt authoring.Message) error {
	if last, found := s.lastPrompt(); found && last.Equal(prompt) {
		return nil
	}
	size := len(prompt.Text)
	dropped := len(s.history.keys)
	for dropped > 0 && len(s.history.keys)-dropped < maxHistoryPrompts-1 {
		size += len(s.history.rows[s.history.keys[dropped-1]].Text)
		if size > maxHistoryBytes {
			break
		}
		dropped--
	}
	for _, key := range s.history.keys[:dropped] {
		s.history.drop(c, key)
	}
	_, err := s.history.add(c, prompt)
	return err
}

type Workspace struct {
	Path       string
	LastOpened time.Time
}

type workspaceVisit struct {
	LastOpened time.Time `json:"lastOpened"`
}

func checkVisit(path string, visit workspaceVisit) error {
	if path == "" || visit.LastOpened.IsZero() {
		return errors.New("workspace visit has no path or time")
	}
	return nil
}

// Workspaces returns the last one opened first.
func (s *Store) Workspaces() []Workspace {
	return s.read(func() []Workspace {
		visited := make([]Workspace, 0, len(s.workspaces.rows))
		for path, visit := range s.workspaces.rows {
			visited = append(visited, Workspace{Path: path, LastOpened: visit.LastOpened})
		}
		slices.SortFunc(visited, func(a, b Workspace) int {
			return cmp.Or(b.LastOpened.Compare(a.LastOpened), cmp.Compare(a.Path, b.Path))
		})
		return visited
	})
}

func (s *Store) visit(c *change, path string) error {
	if _, known := s.workspaces.rows[path]; !known && len(s.workspaces.rows) >= maxRecentWorkspaces {
		oldest := slices.MinFunc(slices.Collect(maps.Keys(s.workspaces.rows)), func(a, b string) int {
			return s.workspaces.rows[a].LastOpened.Compare(s.workspaces.rows[b].LastOpened)
		})
		s.workspaces.remove(c, oldest)
	}
	return s.workspaces.put(c, path, workspaceVisit{LastOpened: time.Now().UTC()})
}
