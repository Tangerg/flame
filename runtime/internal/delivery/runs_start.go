package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
)

func startAdmission(evidence operation.CommandEvidence) (*protocol.Started, error) {
	input, err := inputAdmission(evidence)
	if err != nil {
		return nil, err
	}
	return &protocol.Started{
		SessionKey: protocol.SessionKey{SessionID: evidence.SessionID, HistoryID: evidence.HistoryID},
		RunID:      evidence.RunID, UserItemID: input.UserItemID, Delivery: *input,
	}, nil
}

func (h *handler) admitStart(ctx context.Context, in protocol.StartRunRequest, intent runs.CommandIdentity) error {
	command := runs.StartCommand{Acceptance: &intent}
	switch target := in.Target; target.Kind {
	case protocol.StartNew:
		if target.Opening == nil {
			return protocol.ErrInvalidParams
		}
		draft, err := h.sessionDraft(ctx, *target.Opening)
		if err != nil {
			return err
		}
		command.NewSession = &draft
	case protocol.StartExisting:
		basis, err := h.openingBasis(ctx, protocol.SessionKey{SessionID: target.SessionID, HistoryID: target.HistoryID}, target.Condition)
		if err != nil {
			return err
		}
		command.SessionID = basis.SessionID
		command.Basis = &basis
	default:
		return protocol.ErrInvalidParams
	}
	if options := in.Options; options != nil {
		if model := options.Model; model != nil {
			selection, err := selectionFromWire(*model)
			if err != nil {
				return err
			}
			command.ModelSelection = selection
		}
		command.Options = run.Generation(options.GenerationParams).Options()
		if options.MaxModelCalls != nil {
			command.MaxModelCalls = *options.MaxModelCalls
		}
	}
	input, err := h.decodeRunInput(ctx, in.Input)
	if err != nil {
		return err
	}
	command.Input = input
	command.Capabilities = h.runCapabilities()
	// Host-owned preparation runs with its own authority. The opening
	// transaction rechecks the caller's grant before committing the work.
	opening, actor := operation.DetachActor(ctx)
	command.Actor = actor
	if trigger := in.Trigger; trigger != nil {
		if err := bindTrigger(&command, *trigger); err != nil {
			return err
		}
	}
	if _, err := h.RunOpenings.Start(opening, command); err != nil {
		return wireRunStartError(err)
	}
	return nil
}

// openingBasis is the state in which the caller saw that the Session can start
// a Run.
func (h *handler) openingBasis(ctx context.Context, session protocol.SessionKey, condition string) (runs.OpeningBasis, error) {
	id, err := sessionParameter(session.SessionID)
	if err != nil {
		return runs.OpeningBasis{}, err
	}
	info, err := h.Sessions.Info(ctx, id)
	if err != nil {
		return runs.OpeningBasis{}, wireSessionError(err)
	}
	if info.HistoryID != session.HistoryID {
		return runs.OpeningBasis{}, protocol.ErrHistoryChanged
	}
	action, basis, err := h.startAction(ctx, info)
	if err != nil {
		return runs.OpeningBasis{}, err
	}
	if !matchesCondition(action, condition) {
		return runs.OpeningBasis{}, protocol.ErrConditionStale
	}
	return basis, nil
}

func bindTrigger(command *runs.StartCommand, trigger protocol.Trigger) error {
	projectID, err := wireIdentity("trigger.projectId", trigger.ProjectID, identity.ParseProject)
	if err != nil {
		return err
	}
	event := project.BackgroundEvent{ProjectID: projectID, Name: trigger.Event, ID: trigger.OccurrenceID, Version: trigger.OccurrenceVersion, Title: trigger.Title}
	var tools *tool.Restrictions
	var limit int64
	if restrictions := trigger.Restrictions; restrictions != nil {
		if restrictions.MaxModelCalls != nil {
			limit = *restrictions.MaxModelCalls
		}
		if restrictions.Tools != nil || restrictions.ReadOnly {
			var names []builtin.Name
			if restrictions.Tools != nil {
				names = make([]builtin.Name, 0, len(*restrictions.Tools))
				for _, id := range *restrictions.Tools {
					offered, err := identifyTool(id)
					name, builtIn := offered.Ref.BuiltIn()
					if err != nil || !builtIn {
						return protocol.InvalidParameters(fmt.Errorf("trigger restriction names no built-in tool: %q", id.Name))
					}
					names = append(names, name)
				}
			}
			allowed, err := tool.NewRestrictions(names, restrictions.ReadOnly)
			if err != nil {
				return protocol.InvalidParameters(err)
			}
			tools = &allowed
		}
	}
	captured, err := command.BindBackground(event, tools, limit)
	if err != nil {
		return protocol.InvalidParameters(err)
	}
	if presentTrigger(captured) != trigger.TriggerRef {
		return protocol.InvalidParameters(errors.New("trigger names another source than its caller"))
	}
	return nil
}

func (h *handler) decodeRunInput(ctx context.Context, blocks []protocol.InputBlock) ([]transcript.ContentBlock, error) {
	input := make([]transcript.ContentBlock, len(blocks))
	var bytes int64
	for i, block := range blocks {
		switch block.Kind {
		case protocol.InputText:
			input[i] = transcript.ContentBlock{Kind: transcript.TextContent, Text: block.Text}
		case protocol.InputImage, protocol.InputAttachment:
			value, err := h.readContent(ctx, block.Ref)
			if err != nil {
				if errors.Is(err, protocol.ErrContentGone) {
					return nil, protocol.ErrInputInvalid
				}
				return nil, err
			}
			bytes += int64(len(value.Data))
			if value.Purpose != string(protocol.ContentAttachment) || value.SHA256 != block.SHA256 || bytes > UploadLimit(protocol.ContentAttachment) {
				return nil, protocol.ErrInputInvalid
			}
			kind := transcript.AttachmentContent
			if block.Kind == protocol.InputImage {
				kind = transcript.ImageContent
			}
			input[i] = transcript.ContentBlock{Kind: kind, Name: value.Name, Label: block.Alt, MediaType: value.MediaType, Bytes: value.Data}
		default:
			return nil, protocol.ErrInputInvalid
		}
		if err := input[i].ValidateUserInput(); err != nil {
			return nil, protocol.NewFailure(protocol.ErrInputInvalid, fmt.Sprintf("input[%d]: %v", i, err), err)
		}
	}
	return input, nil
}

func inputFailure(err error) (protocol.Failure, bool) {
	if input, ok := errors.AsType[*runs.InputBlockError](err); ok {
		return protocol.NewFailure(protocol.ErrInputInvalid, fmt.Sprintf("input[%d]: %s", input.Index, input.Detail), err), true
	}
	if errors.Is(err, runs.ErrInputRequired) || errors.Is(err, runs.ErrUnsupportedMedia) {
		return protocol.NewFailure(protocol.ErrInputInvalid, "input must contain supported content", err), true
	}
	return nil, false
}

func wireRunStartError(err error) error {
	if invalid, known := inputFailure(err); known {
		return invalid
	}
	if errors.Is(err, runs.ErrIsolationUnavailable) {
		return protocol.ErrIsolationUnavailable
	}
	if errors.Is(err, session.ErrBindingInvalid) {
		return protocol.ErrBindingInvalid
	}
	if unavailable, known := modelSelectionFailure(err); known {
		return unavailable
	}
	if invalid, known := hookConfigurationFailure(err); known {
		return invalid
	}
	if refusal, ok := errors.AsType[*runs.HookRefusalError](err); ok {
		return protocol.NewFailure(protocol.ErrForbidden, run.Diagnostic(refusal), err)
	}
	if missing, ok := errors.AsType[*runs.PluginContextError](err); ok {
		if refusal, refused := frame.RefusalOf(missing.Err); refused {
			return protocol.NewFailure(protocol.ErrPluginRefused, missing.Plugin+": "+refusal.Message, err)
		}
		return protocol.NewFailure(protocol.ErrPluginUnavailable, missing.Plugin+" could not add its context to this message", err)
	}
	switch {
	case errors.Is(err, runs.ErrOpeningChanged):
		return protocol.ErrConditionStale
	case errors.Is(err, runs.ErrNothingToCompact):
		return protocol.ErrNothingToCompact
	case errors.Is(err, sessions.ErrUnresolvedHistory):
		return wireSessionError(err)
	case errors.Is(err, sessions.ErrMaintenancePending):
		return protocol.ErrSessionBusy
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, runs.ErrCommandKeyConflict):
		return protocol.NewFailure(protocol.ErrKeyConflict, errIdempotencyRebound.Error(), err)
	case errors.Is(err, workspace.ErrCWDUnavailable):
		return wireWorkspaceError(err)
	case flamemodel.IsInvalid(err),
		errors.Is(err, runs.ErrInvalidRunOptions),
		errors.Is(err, runs.ErrInvalidStart),
		errors.Is(err, session.ErrInvalid):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	case errors.Is(err, project.ErrArchived):
		return protocol.NewFailure(protocol.ErrBindingInvalid, err.Error(), err)
	case errors.Is(err, project.ErrBackgroundCapacity):
		return protocol.NewFailure(protocol.ErrTriggerBlocked, err.Error(), err)
	case errors.Is(err, project.ErrOccurrenceAdmitted):
		return protocol.NewFailure(protocol.ErrIdentityConflict, err.Error(), err)
	case errors.Is(err, project.ErrInvalid):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	case errors.Is(err, run.ErrSessionBusy):
		return protocol.ErrSessionBusy
	case errors.Is(err, plugin.ErrStale):
		return pluginChanged(err)
	case errors.Is(err, session.ErrNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, project.ErrNotFound):
		return protocol.ErrNotFound
	default:
		return wireModelError(err)
	}
}

func pluginChanged(err error) error {
	return protocol.NewFailure(protocol.ErrConditionStale, "a plugin changed during run preparation", err)
}
