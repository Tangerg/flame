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
	"github.com/Tangerg/flame/sdk/go/extension"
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
	if err != nil {
		return false
	}
	other, err := json.Marshal(b)
	if err != nil {
		return false
	}
	av, bv := jsontext.Value(encoded), jsontext.Value(other)
	return av.Format(jsontext.ReorderRawObjects(true)) == nil && bv.Format(jsontext.ReorderRawObjects(true)) == nil && bytes.Equal(av, bv)
}

func loadArchive(data []byte) (protocol.Archive, error) {
	var header struct {
		Format   string `json:"format"`
		Revision string `json:"revision"`
	}
	var art protocol.Archive
	if len(data) > protocol.MaximumArchiveBytes || json.Unmarshal(data, &header) != nil || header.Format != protocol.ArchiveFormat {
		return art, protocol.ErrArchiveInvalid
	}
	if header.Revision != protocol.ArchiveRevision {
		return art, protocol.ErrArchiveRevision
	}
	if err := protocol.DecodeWire(data, &art); err != nil {
		return art, protocol.NewFailure(protocol.ErrArchiveInvalid, err.Error(), err)
	}
	if art.ExportedAt.IsZero() || art.Runs == nil || art.Items == nil || art.Inputs == nil || art.ToolResults == nil || art.Messages == nil || art.Blobs == nil {
		return art, protocol.ErrArchiveInvalid
	}
	return art, nil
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
	out.Favorite = value.Favorite
	if art.Plan != nil {
		state, err := restoreArchivePlan(value.ID, *art.Plan)
		if err != nil {
			return out, err
		}
		doc := state.Document()
		out.Plan, out.PlanSource = doc.Steps, doc.Source
	}
	roots, err := messageOwners(art.Runs, len(art.Messages))
	if err != nil {
		return out, err
	}
	runIDs := make(map[string]run.Run, len(art.Runs))
	for _, record := range art.Runs {
		restored, err := restoreArchiveRun(id, record)
		if err != nil {
			return out, fmt.Errorf("run %q: %w", record.ID, err)
		}
		runIDs[record.ID] = restored
		out.Runs = append(out.Runs, restored)
	}
	if err := restoreArchiveItems(&out, art, runIDs); err != nil {
		return out, err
	}
	members := make(map[string]string, len(out.Items))
	for _, item := range art.Items {
		members[item.ID] = runIDs[item.RunID].Lineage().TreeRootID(runIDs[item.RunID].ID()).String()
	}
	for i, record := range art.Messages {
		if record.Index != strconv.Itoa(i) || record.RootRunID != roots[i] || record.ItemID != "" && members[record.ItemID] != record.RootRunID {
			return out, fmt.Errorf("message %d is outside its recorded root", i)
		}
		var message chat.Message
		if err := json.Unmarshal(record.Payload, &message, json.RejectUnknownMembers(true)); err != nil {
			return out, err
		}
		portable, err := portableModelMessage(message)
		if err != nil {
			return out, err
		}
		// Incoming payloads must already be portable. Never repair an archive on import.
		if string(message.Role) != record.Role || !equivalentJSON(record.Payload, portable) {
			return out, fmt.Errorf("message %d does not match its model contract", i)
		}
		out.Messages = append(out.Messages, portable)
	}
	return out, out.Validate()
}

func restoreArchivePlan(sessionID string, document protocol.Plan) (plan.State, error) {
	id := planID(sessionID)
	revision, err := archiveNumber(strings.TrimPrefix(document.Version, id+"."))
	if err != nil || document.SessionID != sessionID || document.ID != id || revision == 0 {
		return plan.State{}, errors.New("plan identity or revision is invalid")
	}
	source := extension.ContributionSource{InstallationID: document.Author.InstallationID, Release: document.Author.Release, Contribution: document.Author.ContributionID}
	if err := source.Validate(); err != nil {
		return plan.State{}, err
	}
	steps, err := restoreArchiveSteps(document.Steps)
	if err != nil {
		return plan.State{}, err
	}
	restored, err := plan.Restore(plan.Snapshot{Source: source, Steps: steps, Revision: uint64(revision), UpdatedAt: document.UpdatedAt})
	if err != nil {
		return plan.State{}, err
	}
	ref, err := presentPlanRef(sessionID, restored)
	if err != nil || ref != document.PlanRef {
		return plan.State{}, errors.New("invalid plan source")
	}
	return restored, nil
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
