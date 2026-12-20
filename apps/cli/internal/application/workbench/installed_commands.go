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
	Intent    string                    `json:"intent"`
	CommandID authoring.CommandID       `json:"commandId"`
	Binding   protocol.InvocationTarget `json:"binding"`
	Replay    authoring.ReplayGuard     `json:"replay"`
}

func (p PendingInstalledCommand) validate() error {
	if strings.TrimSpace(p.Intent) == "" || p.Intent != strings.TrimSpace(p.Intent) {
		return errors.New("installed command intent is empty or padded")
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
		if _, duplicate := s.installedCommands[command.Intent]; duplicate {
			return errors.New("duplicate installed command intent")
		}
		if _, duplicate := identities[command.CommandID]; duplicate {
			return errors.New("duplicate installed command identity")
		}
		identities[command.CommandID] = struct{}{}
		s.installedCommands[command.Intent] = command
	}
	return nil
}

func (s *Store) PendingInstalledCommand(intent string) (PendingInstalledCommand, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, found := s.installedCommands[intent]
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
	if existing, found := s.installedCommands[command.Intent]; found {
		if existing == command {
			return nil
		}
		return errors.New("another installed command is already pending for this intent")
	}
	for _, existing := range s.installedCommands {
		if existing.CommandID == command.CommandID {
			return errors.New("installed command identity belongs to another intent")
		}
	}
	next := maps.Clone(s.installedCommands)
	next[command.Intent] = command
	return s.save(installedCommandsName, sortedInstalledCommands(next), func() { s.installedCommands = next })
}

func (s *Store) retireInstalledCommand(command PendingInstalledCommand) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, found := s.installedCommands[command.Intent]
	if !found {
		return nil
	}
	if existing != command {
		return errors.New("installed command does not match the acknowledged intent")
	}
	next := maps.Clone(s.installedCommands)
	delete(next, command.Intent)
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

type InstalledCaller interface {
	CallPlugin(context.Context, protocol.CallPluginRequest, authoring.CommandID) (*protocol.PluginOutput, error)
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
}

func ExecuteInstalledCommand(ctx context.Context, caller InstalledCaller, store *Store, intent string, policy mutation.ReplayPolicy, prepare func(context.Context) (protocol.CallPluginRequest, error)) error {
	if store == nil {
		return ErrUnavailable
	}
	pending, exists := store.PendingInstalledCommand(intent)
	var request protocol.CallPluginRequest
	if !exists {
		prepared, err := prepare(ctx)
		if err != nil {
			return err
		}
		guard, err := policy.NewGuard()
		if err != nil {
			return err
		}
		pending = PendingInstalledCommand{Intent: intent, CommandID: mutation.NewCommandID(), Binding: prepared.InvocationTarget, Replay: guard}
		if err := store.stageInstalledCommand(pending); err != nil {
			return fmt.Errorf("stage installed command: %w", err)
		}
		request = prepared
	}
	if _, err := policy.Delivery(pending.Replay, exists); err != nil {
		return err
	}
	if err := store.DispatchReady(); err != nil {
		return err
	}
	var err error
	if exists {
		key := string(pending.CommandID)
		lookup, readErr := caller.GetCommand(ctx, protocol.GetCommandRequest{Key: key})
		if readErr != nil {
			return errors.Join(authoring.ErrCommandOutcomeUnknown, readErr)
		}
		_, err = lookup.PluginOutput(pending.Replay.Namespace(), "plugins.call", key, pending.Binding)
	} else {
		var reply *protocol.PluginOutput
		reply, err = caller.CallPlugin(ctx, request, pending.CommandID)
		if err == nil && reply == nil {
			err = protocol.ErrInvalidResponse
		}
	}
	if err != nil {
		_, refused := errors.AsType[protocol.Failure](err)
		if mutation.AcknowledgementUncertain(err) || (!refused && !errors.Is(err, protocol.ErrCommandRetired) && !errors.Is(err, protocol.ErrPluginRefused)) {
			return fmt.Errorf("installed command outcome remains unknown: %w", errors.Join(authoring.ErrCommandOutcomeUnknown, err))
		}
	}
	if retireErr := store.retireInstalledCommand(pending); retireErr != nil {
		return errors.Join(err, fmt.Errorf("retire installed command intent: %w", retireErr))
	}
	return err
}
