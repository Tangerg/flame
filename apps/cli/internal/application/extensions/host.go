package extensions

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

var ErrPluginNotFound = errors.New("extensions: plugin not found")

type LifecyclePhase string

const (
	PluginAvailable LifecyclePhase = "available"
	PluginLoaded    LifecyclePhase = "loaded"
	PluginSkipped   LifecyclePhase = "skipped"
	PluginFailed    LifecyclePhase = "failed"
)

type LifecycleResult struct {
	PluginID string
	Phase    LifecyclePhase
	Err      error
}

type Status struct {
	ID       string
	Version  string
	Requires []string
	Source   string
	Phase    LifecyclePhase
	Detail   string
}

type Host struct {
	plugins map[string]Plugin
	order   []string // Dependency order is fixed at discovery.

	mu     sync.RWMutex
	loaded []string // Reloaded packages follow those that stayed active.
	issues map[string]LifecycleResult
}

func NewHost(plugins []Plugin) (*Host, []LifecycleResult) {
	resolved := resolve(plugins)
	h := &Host{
		plugins: make(map[string]Plugin, len(resolved.plugins)),
		order:   resolved.order,
		issues:  make(map[string]LifecycleResult),
	}
	for _, plugin := range resolved.plugins {
		h.plugins[plugin.ID] = plugin
	}
	results := make([]LifecycleResult, 0, len(resolved.plugins))
	for _, issue := range resolved.issues {
		results = append(results, h.recordIssue(issue.PluginID, PluginSkipped, issue.Err))
	}
	for _, id := range h.order {
		results = append(results, h.load(id))
	}
	return h, results
}

func (h *Host) Commands() []OwnedCommand {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var result []OwnedCommand
	for _, id := range h.loaded {
		for _, command := range h.plugins[id].Commands {
			command.Descriptor.Aliases = slices.Clone(command.Descriptor.Aliases)
			result = append(result, OwnedCommand{PluginID: id, Command: command})
		}
	}
	return result
}

func (h *Host) Statuses() []Status {
	h.mu.RLock()
	defer h.mu.RUnlock()
	statuses := make([]Status, 0, len(h.plugins))
	seen := make(map[string]bool, len(h.order))
	for _, id := range h.order {
		statuses = append(statuses, h.status(id))
		seen[id] = true
	}
	for id := range h.plugins {
		if !seen[id] {
			statuses = append(statuses, h.status(id))
		}
	}
	slices.SortFunc(statuses[len(h.order):], func(a, b Status) int { return strings.Compare(a.ID, b.ID) })
	return statuses
}

func (h *Host) status(id string) Status {
	plugin := h.plugins[id]
	status := Status{
		ID: id, Version: plugin.Version, Requires: slices.Clone(plugin.Requires), Source: plugin.Source,
		Phase: PluginAvailable,
	}
	if issue, found := h.issues[id]; found {
		status.Phase, status.Detail = issue.Phase, issue.Err.Error()
	} else if slices.Contains(h.loaded, id) {
		status.Phase = PluginLoaded
	}
	return status
}

func (h *Host) Affected(id string) ([]string, error) {
	closure, err := h.dependentClosure(id)
	if err != nil {
		return nil, err
	}
	affected := make([]string, 0, len(closure))
	for _, candidate := range h.order {
		if closure[candidate] {
			affected = append(affected, candidate)
			delete(closure, candidate)
		}
	}
	unresolved := len(affected)
	for candidate := range closure {
		affected = append(affected, candidate)
	}
	slices.Sort(affected[unresolved:])
	return affected, nil
}

func (h *Host) Reload(id string) ([]LifecycleResult, error) {
	closure, err := h.dependentClosure(id)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.unload(closure)
	results := make([]LifecycleResult, 0, len(closure))
	for _, candidate := range h.order {
		if closure[candidate] {
			results = append(results, h.load(candidate))
		}
	}
	if len(results) == 0 {
		return []LifecycleResult{h.issues[id]}, nil
	}
	return results, nil
}

func (h *Host) Unload(id string) error {
	closure, err := h.dependentClosure(id)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.unload(closure)
	return nil
}

func (h *Host) dependentClosure(id string) (map[string]bool, error) {
	if _, found := h.plugins[id]; !found {
		return nil, fmt.Errorf("%w: %s", ErrPluginNotFound, id)
	}
	closure := map[string]bool{id: true}
	for changed := true; changed; {
		changed = false
		for candidate, plugin := range h.plugins {
			if closure[candidate] {
				continue
			}
			if slices.ContainsFunc(plugin.Requires, func(dependency string) bool { return closure[dependency] }) {
				closure[candidate] = true
				changed = true
			}
		}
	}
	return closure, nil
}

func (h *Host) unload(ids map[string]bool) {
	h.loaded = slices.DeleteFunc(h.loaded, func(id string) bool { return ids[id] })
	// Discovery failures stay visible even when the package cannot be activated.
	for _, id := range h.order {
		if ids[id] {
			delete(h.issues, id)
		}
	}
}

func (h *Host) load(id string) LifecycleResult {
	plugin := h.plugins[id]
	for _, dependency := range plugin.Requires {
		if !slices.Contains(h.loaded, dependency) {
			return h.recordIssue(id, PluginSkipped, fmt.Errorf("extensions: plugin %q requires inactive plugin %q", id, dependency))
		}
	}
	if err := h.checkCommands(plugin); err != nil {
		return h.recordIssue(id, PluginFailed, fmt.Errorf("load plugin %q: %w", id, err))
	}
	h.loaded = append(h.loaded, id)
	return LifecycleResult{PluginID: id, Phase: PluginLoaded}
}

func (h *Host) checkCommands(plugin Plugin) error {
	owners := make(map[string]string)
	for _, id := range h.loaded {
		for _, command := range h.plugins[id].Commands {
			for _, identity := range command.Descriptor.Identities() {
				owners[identity] = id
			}
		}
	}
	for _, command := range plugin.Commands {
		if err := command.validate(); err != nil {
			return err
		}
		for _, identity := range command.Descriptor.Identities() {
			if owner, taken := owners[identity]; taken {
				return fmt.Errorf("extensions: plugin %q cannot contribute command identity %q; owned by %q", plugin.ID, identity, owner)
			}
			owners[identity] = plugin.ID
		}
	}
	return nil
}

func (h *Host) recordIssue(id string, phase LifecyclePhase, err error) LifecycleResult {
	result := LifecycleResult{PluginID: id, Phase: phase, Err: err}
	h.issues[id] = result
	return result
}
