// Package journal keeps the commands that this user's flame processes sent and
// that nobody has seen the end of, so a later process can still find it out.
package journal

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Entry is one command without a known end. User text, credentials, file bytes
// and provider payloads never enter it.
type Entry struct {
	mutation.Command `json:"command"`
	Method           string `json:"method"`
	// Action is a digest of Write.Action. Nobody asks for a one-shot command
	// again, so it has none.
	Action string `json:"action"`
	// Restore lets a later process recognize the file that a command imports.
	Restore *RestoreSelection `json:"restore,omitzero"`
	Plugin  *PluginCall       `json:"plugin,omitzero"`
}

type RestoreSelection struct {
	SessionID   string               `json:"sessionId"`
	WorkspaceID string               `json:"workspaceId"`
	SHA256      string               `json:"sha256"`
	Mode        protocol.RestoreMode `json:"mode"`
	Existing    *protocol.SessionKey `json:"existing,omitzero"`
	Preview     protocol.Preview     `json:"preview"`
}

// PluginCall names the place in the terminal that called a plugin.
type PluginCall struct {
	Slot    string                    `json:"slot"`
	Binding protocol.InvocationTarget `json:"binding"`
}

// Storage is shared with the other processes, so it is read anew each time.
type Storage interface {
	Entries() ([]Entry, error)
	Add(Entry) error
	Remove(mutation.CommandID) error
	Close() error
}

type Journal struct {
	storage Storage
	policy  mutation.ReplayPolicy

	mu       sync.Mutex
	inFlight map[mutation.CommandID]bool
	// requests has the digests of whole requests, which no Entry may have.
	requests map[mutation.CommandID]string
	// ended tells why the record of a command outlasts the command.
	ended map[mutation.CommandID]error
}

func New(storage Storage, policy mutation.ReplayPolicy) *Journal {
	return &Journal{
		storage: storage, policy: policy,
		inFlight: make(map[mutation.CommandID]bool), requests: make(map[mutation.CommandID]string),
		ended: make(map[mutation.CommandID]error),
	}
}

// Close also reports the records that a later process will find although their
// commands have ended.
func (j *Journal) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	var problems []error
	for _, id := range slices.Sorted(maps.Keys(j.ended)) {
		problems = append(problems, fmt.Errorf("command %s has ended, but its record could not be removed: %w", id, j.ended[id]))
	}
	return errors.Join(append(problems, j.storage.Close())...)
}

// Pending returns the oldest command first.
func (j *Journal) Pending() ([]Entry, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.pendingLocked()
}

func (j *Journal) pendingLocked() ([]Entry, error) {
	entries, err := j.storage.Entries()
	entries = slices.DeleteFunc(entries, func(entry Entry) bool { return j.ended[entry.ID] != nil })
	slices.SortFunc(entries, func(a, b Entry) int {
		if order := a.Until.Compare(b.Until); order != 0 {
			return order
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	return entries, err
}

// Find returns the unanswered command of an action, or nil.
func (j *Journal) Find(method string, action any) (*Entry, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.findLocked(method, action)
}

func (j *Journal) findLocked(method string, action any) (*Entry, error) {
	entries, err := j.pendingLocked()
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Method != method {
			continue
		}
		digest, err := fingerprint(entry.ID, method, action)
		if err != nil {
			return nil, err
		}
		if entry.Action == digest {
			return &entry, nil
		}
	}
	return nil, nil
}

// Acknowledge removes the command that a lookup proves to have ended.
func (j *Journal) Acknowledge(lookup protocol.CommandLookup) error {
	entries, err := j.storage.Entries()
	if err != nil {
		return err
	}
	at := slices.IndexFunc(entries, func(entry Entry) bool { return string(entry.ID) == lookup.Key })
	if at < 0 {
		return errors.New("command is no longer recorded")
	}
	entry := entries[at]
	var binding *protocol.InvocationTarget
	if entry.Plugin != nil {
		binding = &entry.Plugin.Binding
	}
	if !lookup.Settled(j.policy.Scope(), entry.Method, lookup.Key, binding) {
		return errors.New("command has no matching final evidence")
	}
	return j.Forget(entry.ID)
}

func (j *Journal) claim(id mutation.CommandID) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.inFlight[id] {
		return mutation.Unsettled(errors.New("the same change is still on its way"))
	}
	j.inFlight[id] = true
	return nil
}

// finish keeps the command on record as long as its end is unknown. A record
// that cannot be removed does not change how the command ended.
func (j *Journal) finish(entry Entry, end error) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.inFlight, entry.ID)
	if errors.Is(end, mutation.ErrOutcomeUnknown) {
		return &Unanswered{Entry: entry, Cause: end}
	}
	if err := j.forgetLocked(entry.ID); err != nil {
		j.ended[entry.ID] = err
	}
	return end
}

// Forget drops a command that has ended, if it is still recorded.
func (j *Journal) Forget(id mutation.CommandID) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.forgetLocked(id)
}

func (j *Journal) forgetLocked(id mutation.CommandID) error {
	if err := j.storage.Remove(id); err != nil {
		return err
	}
	delete(j.requests, id)
	return nil
}
