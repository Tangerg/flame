package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
)

func (s *Handler) StartRun(ctx context.Context, in protocol.StartRunRequest) (*protocol.Started, error) {
	evidence, err := s.admitRunCommand(ctx, runs.CommandStartOpening, func(command *runs.CommandIdentity) error {
		return s.start(ctx, in, command)
	})
	if err != nil {
		return nil, err
	}
	return startAdmission(evidence)
}

func startAdmission(evidence operation.CommandEvidence) (*protocol.Started, error) {
	input, err := inputAdmission(evidence)
	if err != nil {
		return nil, err
	}
	return &protocol.Started{
		SessionKey: protocol.SessionKey{SessionID: evidence.SessionID, HistoryID: evidence.HistoryID},
		RunID:      evidence.RunID, UserItemID: input.UserItemID, Delivery: input,
	}, nil
}

func (s *Handler) start(ctx context.Context, in protocol.StartRunRequest, identity *runs.CommandIdentity) error {
	command := runs.StartCommand{Acceptance: identity}
	switch target := in.Target; target.Kind {
	case protocol.StartNew:
		if target.Opening == nil {
			return protocol.ErrInvalidParams
		}
		draft, err := s.sessionDraft(ctx, *target.Opening)
		if err != nil {
			return err
		}
		command.NewSession = &draft
	case protocol.StartExisting:
		id, err := sessionParameter(target.SessionID)
		if err != nil {
			return err
		}
		info, err := s.sessions.Info(ctx, id)
		if err != nil {
			return wireSessionErr(err)
		}
		if info.HistoryID != target.HistoryID {
			return protocol.ErrHistoryChanged
		}
		action, basis, err := s.startAction(ctx, info)
		if err != nil {
			return err
		}
		if !matchesCondition(action, target.Condition) {
			return protocol.ErrConditionStale
		}
		command.SessionID = id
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
		command.Options = rundomain.Generation(options.GenerationParams).Options()
		if options.MaxModelCalls != nil {
			command.MaxModelCalls = *options.MaxModelCalls
		}
	}
	input, err := s.decodeRunInput(ctx, in.Input)
	if err != nil {
		return err
	}
	command.Input = input
	command.Capabilities = s.runCapabilities()
	// Host-owned preparation runs with its own authority. The opening
	// transaction rechecks the caller's grant before committing the work.
	opening, actor := operation.DetachActor(ctx)
	command.Actor = actor
	if trigger := in.Trigger; trigger != nil {
		if err := bindTrigger(&command, *trigger); err != nil {
			return err
		}
	}
	if _, err := s.runOpenings.Start(opening, command); err != nil {
		return wireRunStartErr(err)
	}
	return nil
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
					ref, _, err := identifyTool(id)
					name, ok := ref.BuiltIn()
					if err != nil || !ok {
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

func (s *Handler) decodeRunInput(ctx context.Context, blocks []protocol.InputBlock) ([]transcript.ContentBlock, error) {
	input := make([]transcript.ContentBlock, len(blocks))
	var bytes int64
	for i, block := range blocks {
		switch block.Kind {
		case protocol.InputText:
			input[i] = transcript.ContentBlock{Kind: transcript.TextContent, Text: block.Text}
		case protocol.InputImage, protocol.InputAttachment:
			value, err := s.readContent(ctx, block.Ref)
			if err != nil {
				if errors.Is(err, ErrContentGone) {
					return nil, protocol.ErrInputInvalid
				}
				return nil, err
			}
			bytes += int64(len(value.Data))
			if value.Purpose != "attachment" || value.SHA256 != block.SHA256 || bytes > UploadLimit("attachment") {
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

func inputError(err error) error {
	if input, ok := errors.AsType[*runs.InputBlockError](err); ok {
		return protocol.NewFailure(protocol.ErrInputInvalid, fmt.Sprintf("input[%d]: %s", input.Index, input.Detail), err)
	}
	if errors.Is(err, runs.ErrInputRequired) || errors.Is(err, runs.ErrUnsupportedMedia) {
		return protocol.NewFailure(protocol.ErrInputInvalid, "input must contain supported content", err)
	}
	return nil
}

func wireRunStartErr(err error) error {
	if invalid := inputError(err); invalid != nil {
		return invalid
	}
	if errors.Is(err, runs.ErrIsolationUnavailable) {
		return protocol.ErrIsolationUnavailable
	}
	if errors.Is(err, session.ErrBindingInvalid) {
		return protocol.ErrBindingInvalid
	}
	if unavailable := modelSelectionProblem(err); unavailable != nil {
		return unavailable
	}
	if invalid := hookConfigurationProblem(err); invalid != nil {
		return invalid
	}
	if refusal, ok := errors.AsType[*runs.PromptRejectedError](err); ok {
		return protocol.NewFailure(protocol.ErrForbidden, rundomain.Diagnostic(refusal), err)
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
	case errors.Is(err, sessions.ErrUnresolvedHistory):
		return wireSessionErr(err)
	case errors.Is(err, sessions.ErrMaintenancePending):
		return protocol.ErrSessionBusy
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, runs.ErrCommandKeyConflict):
		return protocol.NewFailure(protocol.ErrKeyConflict, errIdempotencyRebound.Error(), err)
	case errors.Is(err, workspaceapp.ErrPromptSourceTooLarge), errors.Is(err, workspaceapp.ErrCWDUnavailable):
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
	case errors.Is(err, rundomain.ErrSessionBusy):
		return protocol.ErrSessionBusy
	case errors.Is(err, runs.ErrInstallationChanged), errors.Is(err, framehost.ErrStaleBinding):
		return pluginChanged(err)
	case errors.Is(err, session.ErrNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, project.ErrNotFound):
		return protocol.ErrNotFound
	default:
		return mapModelError(err)
	}
}

func pluginChanged(err error) error {
	return protocol.NewFailure(protocol.ErrConditionStale, "a plugin changed during run preparation", err)
}
