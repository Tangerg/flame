package workbench

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const installedCommandsName = "installed-commands"

type PendingInstalledCommand struct {
	Slot      string                    `json:"slot"`
	CommandID authoring.CommandID       `json:"commandId"`
	Binding   protocol.InvocationTarget `json:"binding"`
	Replay    authoring.ReplayGuard     `json:"replay"`
}

func (p PendingInstalledCommand) validate() error {
	if strings.TrimSpace(p.Slot) == "" || p.Slot != strings.TrimSpace(p.Slot) {
		return errors.New("installed command slot is empty or padded")
	}
	return errors.Join(p.CommandID.Validate(), p.Replay.Validate(), protocol.ValidateWireTree(p.Binding), p.Binding.Target.Validate())
}

func (s *Store) loadInstalledCommands() error {
	var commands []PendingInstalledCommand
	if err := s.loadOptional(installedCommandsName, &commands); err != nil {
		return fmt.Errorf("load installed commands: %w", err)
	}
	identities := make(map[authoring.CommandID]struct{}, len(commands))
	for _, command := range commands {
		if err := command.validate(); err != nil {
			return err
		}
		if _, duplicate := s.installedCommands[command.Slot]; duplicate {
			return errors.New("duplicate installed command slot")
		}
		if _, duplicate := identities[command.CommandID]; duplicate {
			return errors.New("duplicate installed command identity")
		}
		identities[command.CommandID] = struct{}{}
		s.installedCommands[command.Slot] = command
	}
	return nil
}

func (s *Store) PendingInstalledCommand(slot string) (PendingInstalledCommand, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, found := s.installedCommands[slot]
	return pending, found
}

func (s *Store) PendingInstalledCommands() []PendingInstalledCommand {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sortedInstalledCommands(s.installedCommands)
}

func (s *Store) stageInstalledCommand(command PendingInstalledCommand) error {
	if err := command.validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.installedCommands[command.Slot]; found {
		return errors.New("another installed command is already pending for this action")
	}
	for _, existing := range s.installedCommands {
		if existing.CommandID == command.CommandID {
			return errors.New("installed command identity belongs to another slot")
		}
	}
	next := maps.Clone(s.installedCommands)
	next[command.Slot] = command
	return s.save(installedCommandsName, sortedInstalledCommands(next), func() { s.installedCommands = next })
}

func (s *Store) retireInstalledCommand(command PendingInstalledCommand) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, found := s.installedCommands[command.Slot]
	if !found {
		return nil
	}
	if existing != command {
		return errors.New("installed command does not match the acknowledged slot")
	}
	next := maps.Clone(s.installedCommands)
	delete(next, command.Slot)
	return s.save(installedCommandsName, sortedInstalledCommands(next), func() { s.installedCommands = next })
}

func sortedInstalledCommands(commands map[string]PendingInstalledCommand) []PendingInstalledCommand {
	keys := slices.Sorted(maps.Keys(commands))
	result := make([]PendingInstalledCommand, 0, len(keys))
	for _, key := range keys {
		result = append(result, commands[key])
	}
	return result
}

type installedSender interface {
	CallPlugin(context.Context, protocol.CallPluginRequest, authoring.CommandID) (*protocol.PluginOutput, error)
}

type installedReader interface {
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
}

// The action slot excludes concurrent submissions. It cannot prove that
// two form submissions have the same payload, even in the same workspace.
func (s *Store) SubmitInstalledCommand(ctx context.Context, caller installedSender, slot string, policy mutation.ReplayPolicy, request protocol.CallPluginRequest) error {
	if s == nil {
		return ErrUnavailable
	}
	guard, err := policy.NewGuard()
	if err != nil {
		return err
	}
	if err := policy.Admit(guard); err != nil {
		return err
	}
	pending := PendingInstalledCommand{Slot: slot, CommandID: mutation.NewCommandID(), Binding: request.InvocationTarget, Replay: guard}
	if err := s.stageInstalledCommand(pending); err != nil {
		return fmt.Errorf("stage installed command: %w", err)
	}
	if err := s.DispatchReady(); err != nil {
		return err
	}
	reply, err := caller.CallPlugin(ctx, request, pending.CommandID)
	if err == nil && reply == nil {
		err = protocol.ErrInvalidResponse
	}
	return s.settleInstalledCommand(pending, err)
}

func (s *Store) CheckInstalledCommand(ctx context.Context, caller installedReader, key string, policy mutation.ReplayPolicy) error {
	if s == nil {
		return ErrUnavailable
	}
	for _, pending := range s.PendingInstalledCommands() {
		if string(pending.CommandID) != key {
			continue
		}
		if !policy.SameStore(pending.Replay) {
			return mutation.ErrReplayGuaranteeUnavailable
		}
		lookup, err := caller.GetCommand(ctx, protocol.GetCommandRequest{Key: key})
		if err != nil {
			return errors.Join(authoring.ErrCommandOutcomeUnknown, err)
		}
		_, err = lookup.PluginOutput(pending.Replay.Namespace(), "plugins.call", key, pending.Binding)
		// The terminal action needs proof of completion, never the private result body.
		if errors.Is(err, protocol.ErrResultUnavailable) && lookup.Outcome == protocol.DecisionDone {
			err = nil
		}
		return s.settleInstalledCommand(pending, err)
	}
	return errors.New("no unconfirmed plugin command with that ID")
}

func (s *Store) settleInstalledCommand(pending PendingInstalledCommand, err error) error {
	if err != nil {
		decision, verified := errors.AsType[*protocol.CommandError](err)
		failed := verified && decision.Evidence.Outcome == protocol.DecisionFailed
		if !failed && (mutation.OutcomeUnknown(err) || !mutation.DefinitelyRejected(err)) {
			return fmt.Errorf("installed command outcome remains unknown: %w", errors.Join(authoring.ErrCommandOutcomeUnknown, err))
		}
	}
	if retireErr := s.retireInstalledCommand(pending); retireErr != nil {
		return errors.Join(err, fmt.Errorf("retire installed command slot: %w", retireErr))
	}
	return err
}
