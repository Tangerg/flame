package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type Memory struct {
	contract      *plugincontract.Capability
	recall        frame.TypedMethod[memorycontract.ContextV1Input, memorycontract.ContextV1Output]
	maintenance   frame.TypedMethod[memorycontract.MaintainV2Input, memorycontract.MaintainV2Output]
	installations plugins.Store
	utility       modeladapter.AuxiliaryResolver
	embedder      func(context.Context) (*modeladapter.Embedder, bool, error)
	commands      *CommandCalls
}

type MemoryConfig struct {
	Installations plugins.Store
	Utility       modeladapter.AuxiliaryResolver
	Embeddings    func(context.Context) (*modeladapter.Embedder, bool, error)
	Commands      *CommandCalls
}

func NewMemory(config MemoryConfig) (*Memory, error) {
	for _, required := range []struct {
		name  string
		value any
	}{{"installation store", config.Installations}, {"utility resolver", config.Utility}, {"embedding resolver", config.Embeddings}} {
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
	recall, recallErr := plugincontract.BindMethod[memorycontract.ContextV1Input, memorycontract.ContextV1Output](contract, memorycontract.ContextV1Method)
	maintenance, maintenanceErr := plugincontract.BindMethod[memorycontract.MaintainV2Input, memorycontract.MaintainV2Output](contract, memorycontract.MaintainV2Method)
	if err := errors.Join(recallErr, maintenanceErr); err != nil {
		return nil, err
	}
	return &Memory{contract: contract, recall: recall, maintenance: maintenance, installations: config.Installations, utility: config.Utility, embedder: config.Embeddings, commands: config.Commands}, nil
}

func (m *Memory) Context(ctx context.Context, project, text string) (_ execution.MemoryContext, returned error) {
	location, lease, err := contributionSession(ctx, m.commands.framework, m.installations, m.commands.selections, m.commands.backends, m.contract)
	if errors.Is(err, errInactive) {
		return execution.MemoryContext{}, nil
	}
	if err != nil {
		return execution.MemoryContext{}, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	input := memorycontract.ContextV1Input{Project: project, Query: strings.TrimSpace(text)}
	var scoped []frame.Implementation
	if input.Query != "" {
		embedder, enabled, err := m.embedder(ctx)
		if err != nil {
			slog.WarnContext(ctx, "memory: lexical recall without embeddings", telemetry.Error(err))
		}
		if enabled {
			defer func() { returned = errors.Join(returned, embedder.Close(ctx)) }()
			if scoped, err = MemoryServices(nil, embedder); err != nil {
				return execution.MemoryContext{}, err
			}
			input.EmbeddingSpace = embedder.ID()
		}
	}
	result, err := query(ctx, location, lease, m.recall, input, scoped...)
	if err != nil {
		return execution.MemoryContext{}, err
	}
	owner := location.InstallationID().String() + "/" + location.Digest.String() + "/" + location.ContributionID.String() + "/"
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
	request := memorycontract.MaintainV2Input{
		SessionId: plan.SessionID.String(), Project: execution.MemoryTarget(plan.Project, plan.Workspace), Compacted: work.Compacted,
		Conversation: &memorycontract.Conversation{MessageCount: count, Transcript: plan.Transcript},
	}
	services, err := MemoryServices(m.utility.Model(memoryModelBudget), nil)
	if err != nil {
		return err
	}
	_, err = invokeResolvedCommand(maintenanceInvocation(ctx, memorycontract.MaintainV2Method, plan, binding), m.commands, m.maintenance, request, boundTo(binding), services...)
	return err
}
