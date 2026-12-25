package delivery

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (b blobReader) restoreTool(snap *transcript.ItemSnapshot, item protocol.ArchiveItem, record protocol.ArchiveResult, out *sessions.Snapshot) error {
	var data archivedInvocation
	if err := json.Unmarshal(record.Invocation, &data, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	ref, fingerprint, err := identifyTool(record.Tool)
	if err != nil || !ref.MatchesPublishedName(data.Name) {
		return errors.New("invalid recorded tool identity")
	}
	inv := transcript.ToolInvocation{Source: ref, SourceFingerprint: fingerprint, Name: data.Name, Title: data.Title}
	if data.Rejected != "" {
		if len(data.Arguments) != 0 {
			return errors.New("rejected invocation has arguments")
		}
		inv.Input = transcript.RejectedInput(data.Rejected)
	} else {
		arguments, err := tool.ParseArguments(string(data.Arguments))
		if err != nil {
			return err
		}
		inv.Input = transcript.AdmittedInput(arguments)
	}
	if !bytes.Equal(bytes.TrimSpace(record.Result), []byte("null")) || len(item.Body.Structured) != 0 || item.Body.ResultRef != nil || item.Body.Result != nil {
		value, err := tool.ParseResult(record.Result)
		if err != nil {
			return err
		}
		inv.Result = &value
	}
	if data.OffloadID != "" {
		id, err := transcript.ParseToolResultID(data.OffloadID)
		if err != nil {
			return err
		}
		hash := record.BodySHA
		only := record.ModelOnlySHA != ""
		if only {
			if hash != "" {
				return errors.New("ambiguous tool offload")
			}
			hash = record.ModelOnlySHA
		}
		dataBytes, err := b.read(hash)
		if err != nil || !utf8.Valid(dataBytes) {
			return errors.New("missing full tool output")
		}
		inv.Offload = &transcript.ToolResultRef{ID: id, ModelOnly: only}
		out.ToolResults = append(out.ToolResults, transcript.ToolResultBlob{ID: id, SessionID: snap.Identity.SessionID, CreatedAt: data.OffloadedAt, Body: string(dataBytes)})
	} else if record.BodySHA != "" || record.ModelOnlySHA != "" || !data.OffloadedAt.IsZero() {
		return errors.New("orphaned tool output")
	}
	call := transcript.ToolCallBody{Invocation: inv, FinishedAt: item.FinishedAt}
	if data.Duration != "" {
		n, err := archiveNumber(data.Duration)
		if err != nil {
			return err
		}
		call.ExecutionDuration = new(time.Duration(n))
	}
	if snap.Decision.By == transcript.ResolutionOwnerUser {
		d := item.Body.Resolution
		resolved, err := approval.Resolve(approval.Decision(d.Decision), "", data.Edited, d.Reason)
		if err != nil {
			return err
		}
		call.Approval = &resolved
	} else if data.Edited != nil {
		return errors.New("edited tool arguments lack owner approval")
	}
	if p := item.Body.Problem; p != nil {
		kind, known := toolFailureKinds.domain(p.Code)
		if !known {
			return errors.New("unknown tool failure")
		}
		call.Failure = &tool.Failure{Kind: kind, Detail: p.Message}
	}
	if effects := item.Body.Effects; len(effects) > 0 {
		call.AcknowledgedAt = effects[0].AcknowledgedAt
	}
	snap.Body = call
	return nil
}
