package delivery

import (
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

func (b blobReader) restoreTool(snap *transcript.ItemSnapshot, item protocol.ArchiveItem, out *sessions.Snapshot) error {
	if item.Body.Tool == nil {
		return errors.New("missing archived tool")
	}
	called, err := identifyTool(*item.Body.Tool)
	if err != nil {
		return errors.New("invalid recorded tool identity")
	}
	record := item.Invocation
	inv := transcript.ToolInvocation{Tool: called, Name: record.Name, Title: item.Body.Title}
	if record.Rejected != "" {
		if len(item.Body.Arguments) != 0 {
			return errors.New("rejected invocation has arguments")
		}
		inv.Input = transcript.RejectedInput(record.Rejected)
	} else {
		arguments, err := tool.ParseArguments(string(item.Body.Arguments))
		if err != nil {
			return err
		}
		inv.Input = transcript.AdmittedInput(arguments)
	}
	if len(record.Output) != 0 {
		var result tool.Result
		if err := json.Unmarshal(record.Output, &result); err != nil {
			return err
		}
		inv.Result = &result
	}
	if ref := record.Offload; ref != nil {
		id, err := transcript.ParseToolResultID(ref.ID)
		if err != nil {
			return err
		}
		data, err := b.read(ref.SHA256)
		if err != nil || !utf8.Valid(data) {
			return errors.New("missing full tool output")
		}
		inv.Offload = &transcript.ToolResultRef{ID: id, ModelOnly: ref.ModelOnly}
		out.ToolResults = append(out.ToolResults, transcript.ToolResultBlob{ID: id, SessionID: snap.Identity.SessionID, CreatedAt: ref.CreatedAt, Body: string(data)})
	}
	call := transcript.ToolCallBody{Invocation: inv, FinishedAt: item.FinishedAt}
	if record.DurationNS != "" {
		n, err := archiveNumber(record.DurationNS)
		if err != nil {
			return err
		}
		call.ExecutionDuration = new(time.Duration(n))
	}
	if snap.Decision.By == transcript.ResolutionOwnerUser {
		var edited *tool.Arguments
		if len(item.Body.EditedArguments) != 0 {
			value, err := tool.ParseArguments(string(item.Body.EditedArguments))
			if err != nil {
				return err
			}
			edited = &value
		}
		d := item.Body.Resolution
		resolved, err := approval.Resolve(approval.Decision(d.Decision), "", edited, d.Reason)
		if err != nil {
			return err
		}
		call.Approval = &resolved
	} else if len(item.Body.EditedArguments) != 0 {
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
