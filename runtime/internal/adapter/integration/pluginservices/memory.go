package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	memorycontract "github.com/Tangerg/flame/packages/go-sdk/plugin/memory"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	framevalue "github.com/Tangerg/frame/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/samber/lo"
)

type Memory struct {
	contract      *plugincontract.Capability
	installations plugins.Store
	pool          *mcp.Pool
	callbacks     *pluginmcp.Callbacks
	utility       modeladapter.AuxiliaryResolver
	embedder      func(context.Context) (*modeladapter.Embedder, bool, error)
	commands      *CommandCalls
}

type MemoryConfig struct {
	Installations plugins.Store
	Connections   *mcp.Pool
	Callbacks     *pluginmcp.Callbacks
	Utility       modeladapter.AuxiliaryResolver
	Embeddings    func(context.Context) (*modeladapter.Embedder, bool, error)
	Commands      *CommandCalls
}

func NewMemory(config MemoryConfig) (*Memory, error) {
	for _, required := range []struct {
		name  string
		value any
	}{{"installation store", config.Installations}, {"connections", config.Connections}, {"callbacks", config.Callbacks}, {"utility resolver", config.Utility}, {"embedding resolver", config.Embeddings}} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("memory: %s is required", required.name)
		}
	}
	if config.Commands == nil {
		return nil, errors.New("memory: command routing is required")
	}
	contract, err := plugincontract.ParseCapability([]byte(memorycontract.CapabilityJSON))
	if err != nil {
		return nil, err
	}
	return &Memory{contract: contract, installations: config.Installations, pool: config.Connections, callbacks: config.Callbacks, utility: config.Utility, embedder: config.Embeddings, commands: config.Commands}, nil
}

func (m *Memory) Context(ctx context.Context, project, text string) (_ execution.MemoryContext, returned error) {
	location, borrowed, err := contributionSession(ctx, m.commands.framework, m.installations, m.commands.selections, m.pool, m.contract)
	if errors.Is(err, errInactive) {
		return execution.MemoryContext{}, nil
	}
	if err != nil {
		return execution.MemoryContext{}, err
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	ctx = borrowed.Context()
	session := borrowed.Session()
	input := memorycontract.ContextInput{Project: project, Query: strings.TrimSpace(text)}
	var metadata sdk.ParamsBase
	if input.Query != "" {
		embedder, enabled, err := m.embedder(ctx)
		if err != nil {
			slog.WarnContext(ctx, "memory: lexical recall without embeddings", telemetry.Error(err))
		}
		if enabled {
			defer func() { returned = errors.Join(returned, embedder.Close(ctx)) }()
			ctx, err = queryContext(ctx, location)
			if err != nil {
				return execution.MemoryContext{}, err
			}
			grant, release, err := GrantMemoryModels(ctx, m.callbacks, session, nil, embedder)
			if err != nil {
				return execution.MemoryContext{}, err
			}
			defer release()
			metadata, err = pluginmcp.CallbackMetadata(grant)
			if err != nil {
				return execution.MemoryContext{}, err
			}
			input.EmbeddingSpace = embedder.ID()
		}
	}
	result, err := query[memorycontract.ContextInput, memorycontract.ContextResult](ctx, location, session, memorycontract.ContextV1Method, input, metadata)
	if err != nil {
		return execution.MemoryContext{}, err
	}
	owner := location.InstallationID.String() + "/" + location.Digest.String() + "/" + location.ContributionID.String() + "/"
	return execution.MemoryContext{
		Pinned:   memorySection(owner, result.Pinned),
		Recalled: memorySection(owner, result.Recalled),
	}, nil
}

func memorySection(owner string, section *memorycontract.ContextSection) execution.MemorySection {
	if section == nil {
		return execution.MemorySection{}
	}
	references := make([]string, len(section.Items))
	for index, item := range section.Items {
		references[index] = owner + string(item)
	}
	return execution.MemorySection{Text: section.Text, References: references}
}

func (m *Memory) maintain(ctx context.Context, binding plugins.ContributionBinding, plan runs.MaintenancePlan, work run.CompletedWork) error {
	count, err := framevalue.ParseNumber([]byte(strconv.Itoa(plan.MessageCount)))
	if err != nil {
		return err
	}
	request := memorycontract.MaintenanceInput{
		SessionId: plan.SessionID.String(), Project: execution.MemoryTarget(plan.Project, plan.Workspace), Compacted: work.Compacted,
		Conversation: &memorycontract.Conversation{MessageCount: count, Transcript: plan.Transcript},
	}
	_, err = invokeResolvedCommand[memorycontract.MaintenanceInput, memorycontract.MaintenanceResult](maintenanceInvocation(ctx, memorycontract.MaintainV2Method, plan, binding), m.commands, memorycontract.MaintainV2Method, request, nil, func(context.Context) (plugins.ContributionBinding, error) { return binding, nil }, func(ctx context.Context, _ plugins.ContributionBinding, original *sdk.ClientSession) (sdk.ParamsBase, func() error, error) {
		model, releaseModel, err := m.utility(ctx, modeladapter.AuxiliaryBudget{MaxInputBytes: memorycontract.MaxModelInputBytes, MaxOutputTokens: memorycontract.MaxModelOutputTokens})
		if err != nil {
			return sdk.ParamsBase{}, nil, err
		}
		if releaseModel == nil {
			return sdk.ParamsBase{}, nil, errors.New("memory: captured utility model release is required")
		}
		grant, release, err := GrantMemoryModels(ctx, m.callbacks, original, model.Model(), nil)
		if err != nil {
			return sdk.ParamsBase{}, nil, errors.Join(err, releaseModel())
		}
		metadata, err := pluginmcp.CallbackMetadata(grant)
		if err != nil {
			release()
			return sdk.ParamsBase{}, nil, errors.Join(err, releaseModel())
		}
		return metadata, func() error {
			release()
			return releaseModel()
		}, nil
	})
	return err
}
