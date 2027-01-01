package delivery

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func archiveNumber(raw string) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || strconv.FormatInt(n, 10) != raw {
		return 0, errors.New("expected a nonnegative decimal integer")
	}
	return n, nil
}

func equivalentJSON(a, b any) bool {
	encoded, err := json.Marshal(a)
	return err == nil && matchesArchiveJSON(encoded, b)
}

// A client may reorder object members. Compare the original bytes first and
// keep number spellings exact when ordering is necessary.
func matchesArchiveJSON(original jsontext.Value, value any) bool {
	encoded, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		return false
	}
	if bytes.Equal(original, encoded) {
		return true
	}
	a, b := original.Clone(), jsontext.Value(encoded)
	order := jsontext.ReorderRawObjects(true)
	return a.Format(order) == nil && b.Format(order) == nil && bytes.Equal(a, b)
}

func loadArchive(data []byte) (protocol.Archive, error) {
	var art protocol.Archive
	if len(data) > protocol.MaximumArchiveBytes {
		return art, protocol.ErrArchiveInvalid
	}
	if err := protocol.DecodeWire(data, &art); err != nil {
		var header struct {
			Format   string `json:"format"`
			Revision string `json:"revision"`
		}
		if json.Unmarshal(data, &header) != nil || header.Format != protocol.ArchiveFormat {
			return art, protocol.ErrArchiveInvalid
		}
		return art, wireArchiveError(header.Revision, err)
	}
	return art, nil
}

func wireArchiveError(revision string, err error) error {
	kind := protocol.ErrArchiveInvalid
	if revision != protocol.Version {
		kind = protocol.ErrArchiveRevision
	}
	return protocol.NewFailure(kind, err.Error(), err)
}

func decodeArchive(art protocol.Archive, workspace session.Workspace) (sessions.Snapshot, error) {
	value := art.Session
	var out sessions.Snapshot
	id, err := identity.ParseSession(value.ID)
	if err != nil {
		return out, err
	}
	var selection flamemodel.Selection
	if model := value.Model; model != nil {
		selection, err = selectionFromWire(*model)
		if err != nil {
			return out, err
		}
	}
	out.Session, err = session.Restore(session.Snapshot{ID: id, Title: value.Title, Workspace: workspace, Isolated: value.Isolated, Defaults: session.Defaults{Selection: selection}, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt, Revision: 1})
	if err != nil {
		return out, err
	}
	out.InheritedThrough, err = identity.ParseOptionalRun(value.InheritedThrough)
	if err != nil {
		return out, err
	}
	out.Favorite = value.Favorite
	if art.Plan != nil {
		archived, err := restoreArchivePlan(value.ID, *art.Plan)
		if err != nil {
			return out, err
		}
		out.Plan = archived.Document
	}
	runIDs := make(map[string]run.Run, len(art.Runs))
	for _, record := range art.Runs {
		for i, payload := range record.Messages {
			message, err := restoreArchiveMessage(payload)
			if err != nil {
				return out, fmt.Errorf("run %q message %d: %w", record.ID, i, err)
			}
			out.Messages = append(out.Messages, message)
		}
		restored, err := restoreArchiveRun(id, record, len(out.Messages))
		if err != nil {
			return out, fmt.Errorf("run %q: %w", record.ID, err)
		}
		runIDs[record.ID] = restored.Run
		out.Runs = append(out.Runs, restored)
	}
	if err := restoreArchiveItems(&out, art, runIDs); err != nil {
		return out, err
	}
	return out, out.Validate()
}

func restoreArchiveMessage(payload jsontext.Value) (chat.Message, error) {
	var message chat.Message
	if err := json.Unmarshal(payload, &message, json.RejectUnknownMembers(true)); err != nil {
		return chat.Message{}, err
	}
	portable, err := portableModelMessage(message)
	if err != nil {
		return chat.Message{}, err
	}
	// Incoming payloads must already be portable. Never repair an archive on import.
	if !matchesArchiveJSON(payload, portable) {
		return chat.Message{}, errors.New("message does not match its model contract")
	}
	return portable, nil
}

func restoreArchivePlan(sessionID string, archived protocol.Plan) (plan.Snapshot, error) {
	_, number, _ := strings.Cut(archived.Version, ".")
	revision, err := archiveNumber(number)
	if err != nil {
		return plan.Snapshot{}, fmt.Errorf("plan revision: %w", err)
	}
	author, err := parseChoice(archived.Author)
	if err != nil {
		return plan.Snapshot{}, fmt.Errorf("plan author: %w", err)
	}
	steps, err := restoreArchiveSteps(archived.Steps)
	if err != nil {
		return plan.Snapshot{}, err
	}
	restored, err := plan.Restore(plan.Snapshot{Document: plan.Document{Author: author, Steps: steps}, Revision: uint64(revision), UpdatedAt: archived.UpdatedAt})
	if err != nil {
		return plan.Snapshot{}, err
	}
	snapshot := restored.Snapshot()
	if archived.SessionID != sessionID || archived.PlanRef != presentPlanRef(sessionID, snapshot) {
		return plan.Snapshot{}, errors.New("plan belongs to another session or revision")
	}
	return snapshot, nil
}

func restoreArchiveSteps(entries []protocol.PlanStep) ([]plan.Step, error) {
	if entries == nil {
		return nil, nil
	}
	steps := make([]plan.Step, 0, len(entries))
	for index, entry := range entries {
		status, known := planStatusFromWire(entry.Status)
		if !known {
			return nil, fmt.Errorf("invalid plan step %d status %q", index, entry.Status)
		}
		steps = append(steps, plan.Step{
			ID: entry.ID, Description: entry.Description, Status: status,
		})
	}
	return steps, nil
}

func planStatusFromWire(status protocol.PlanStatus) (plan.Status, bool) {
	switch status {
	case protocol.PlanStatusPending:
		return plan.StatusPending, true
	case protocol.PlanStatusInProgress:
		return plan.StatusInProgress, true
	case protocol.PlanStatusCompleted:
		return plan.StatusCompleted, true
	default:
		return plan.StatusPending, false
	}
}
