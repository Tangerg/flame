package workbench

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const writesName = "pending-writes"

// The locator identifies a selection that can change between attempts.
// User text, credentials, file bytes and provider payloads never enter this log.
type WriteSelection struct {
	Feedback *FeedbackSelection `json:"feedback,omitzero"`
	Restore  *RestoreSelection  `json:"restore,omitzero"`
}
type RestoreSelection struct {
	SessionID   string               `json:"sessionId"`
	WorkspaceID string               `json:"workspaceId"`
	SHA256      string               `json:"sha256"`
	Mode        protocol.RestoreMode `json:"mode"`
	Existing    *protocol.SessionKey `json:"existing,omitzero"`
	Preview     protocol.Preview     `json:"preview"`
}

type FeedbackSelection struct {
	Target protocol.Ref `json:"target"`
	Digest string       `json:"digest"`
}

type PendingWrite struct {
	Method    string                `json:"method"`
	CommandID authoring.CommandID   `json:"key"`
	Replay    authoring.ReplayGuard `json:"replay"`
	Selection WriteSelection        `json:"selection,omitzero"`
}
type writeRecord struct {
	PendingWrite
	Intent  string `json:"intent"`
	Request string `json:"request"`
}

func writeDocument(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	document, err := framevalue.ParseJSON(raw)
	if err != nil {
		return nil, err
	}
	return document.Bytes(), nil
}

func fingerprint(id authoring.CommandID, method string, encoded []byte) string {
	h := hmac.New(sha256.New, []byte(id))
	h.Write([]byte(method))
	h.Write([]byte{0})
	h.Write(encoded)
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Store) writes() ([]writeRecord, error) {
	var entries []writeRecord
	if err := s.loadOptional(writesName, &entries); err != nil {
		return nil, err
	}
	keys := make(map[authoring.CommandID]bool, len(entries))
	for _, entry := range entries {
		if entry.Method == "" || entry.CommandID.Validate() != nil || keys[entry.CommandID] || !entry.Replay.Protected() || entry.Replay.Validate() != nil || len(entry.Intent) != sha256.Size*2 || entry.Request != "" && len(entry.Request) != sha256.Size*2 {
			return nil, errors.New("invalid pending write")
		}
		if (entry.Method == "feedback.record") != (entry.Selection.Feedback != nil) || (entry.Method == "history.restore") != (entry.Selection.Restore != nil) {
			return nil, errors.New("invalid pending write selection")
		}
		keys[entry.CommandID] = true
	}
	return entries, nil
}

func (s *Store) PendingWrites() ([]PendingWrite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.writes()
	pending := make([]PendingWrite, 0, len(entries))
	for _, entry := range entries {
		pending = append(pending, entry.PendingWrite)
	}
	return pending, err
}

func (s *Store) FindWrite(method string, intent any) (*PendingWrite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.writes()
	if err != nil {
		return nil, err
	}
	raw, err := writeDocument(intent)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Method == method && entry.Intent == fingerprint(entry.CommandID, method, raw) {
			return &entry.PendingWrite, nil
		}
	}
	return nil, nil
}

type Write struct {
	Method    string
	Intent    any
	Request   any
	Selection WriteSelection
	Original  authoring.CommandID
	Once      authoring.CommandID
}

type WriteClaim struct {
	CommandID authoring.CommandID
	Delivery  mutation.Delivery
	Replay    authoring.ReplayGuard
	store     *Store
}

func (s *Store) ClaimWrite(policy mutation.ReplayPolicy, write Write) (*WriteClaim, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.dispatchReadyLocked(); err != nil {
		return nil, err
	}
	entries, err := s.writes()
	if err != nil {
		return nil, err
	}
	if write.Once != "" {
		write.Intent = write.Once
	}
	if write.Method == "" || write.Intent == nil && write.Request == nil {
		return nil, errors.New("missing command identity")
	}
	if write.Once != "" {
		if err := write.Once.Validate(); err != nil {
			return nil, err
		}
		for _, existing := range entries {
			if existing.CommandID == write.Once {
				return nil, fmt.Errorf("command %s is already recorded", write.Once)
			}
		}
	}
	request, err := writeDocument(write.Request)
	if err != nil {
		return nil, err
	}
	intent := request
	if write.Intent != nil {
		intent, err = writeDocument(write.Intent)
		if err != nil {
			return nil, err
		}
	}
	var original *writeRecord
	for i, entry := range entries {
		if entry.Method == write.Method && entry.Intent == fingerprint(entry.CommandID, write.Method, intent) {
			original = &entries[i]
			break
		}
	}
	if write.Original != "" && (original == nil || original.CommandID != write.Original) {
		return nil, errors.New("the original command is no longer pending")
	}
	retained := original != nil
	if retained && (write.Request == nil || original.Request == "") {
		return nil, fmt.Errorf("check and acknowledge original %s command %s first: %w", write.Method, original.CommandID, authoring.ErrCommandOutcomeUnknown)
	}
	if !retained {
		guard, err := policy.NewGuard()
		if err != nil {
			return nil, err
		}
		id := write.Once
		if id == "" {
			id = mutation.NewCommandID()
		}
		original = &writeRecord{
			PendingWrite: PendingWrite{Method: write.Method, CommandID: id, Replay: guard, Selection: write.Selection},
			Intent:       fingerprint(id, write.Method, intent),
		}
		if write.Request != nil {
			original.Request = fingerprint(id, write.Method, request)
		}
	}
	id := original.CommandID
	if s.activeWrites[id] {
		return nil, fmt.Errorf("command %s is already in flight", id)
	}
	mode, err := policy.Delivery(original.Replay, retained)
	if err != nil {
		return nil, err
	}
	if !retained {
		if err := s.persistWrites(append(entries, *original)); err != nil {
			return nil, err
		}
	} else if original.Request != fingerprint(id, write.Method, request) {
		// A new version or selection cannot authorize a changed request under the original key.
		mode = mutation.ObserveOnly
	}
	if s.activeWrites == nil {
		s.activeWrites = make(map[authoring.CommandID]bool)
	}
	s.activeWrites[id] = true
	return &WriteClaim{CommandID: id, Delivery: mode, Replay: original.Replay, store: s}, nil
}

func (s *Store) persistWrites(entries []writeRecord) error {
	if len(entries) == 0 {
		return s.commit(RecordChange{Key: writesName})
	}
	record, err := encodeRecord(writesName, entries)
	if err != nil {
		return err
	}
	return s.commit(record)
}

func (s *Store) AcknowledgeWrite(lookup protocol.CommandLookup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := authoring.CommandID(lookup.Key)
	if s.activeWrites[id] {
		return fmt.Errorf("command %s is in flight", id)
	}
	return s.removeWrite(id, &lookup)
}

func (c *WriteClaim) Finish(settled bool) error {
	s := c.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.activeWrites[c.CommandID] {
		return errors.New("command is not in flight")
	}
	delete(s.activeWrites, c.CommandID)
	if !settled {
		return nil
	}
	return s.removeWrite(c.CommandID, nil)
}

func (s *Store) removeWrite(id authoring.CommandID, evidence *protocol.CommandLookup) error {
	entries, err := s.writes()
	if err != nil {
		return err
	}
	for i, entry := range entries {
		if entry.CommandID != id {
			continue
		}
		if evidence != nil && !evidence.Settled(entry.Replay.Namespace(), entry.Method, string(id)) {
			return errors.New("command has no matching final evidence")
		}
		return s.persistWrites(slices.Delete(entries, i, i+1))
	}
	return errors.New("command is no longer recorded")
}
