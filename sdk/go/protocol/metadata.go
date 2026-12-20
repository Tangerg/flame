package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
)

const (
	CommandMember    = "_command"
	MaxCommandWaitMs = 30_000
)

type CommandIn struct {
	Key    string `json:"key"`
	WaitMs *int   `json:"waitMs,omitzero"`
}

// SplitRequest separates command identity before the operation validates and fingerprints the business input.
func SplitRequest(encoded jsontext.Value) (jsontext.Value, CommandOptions, error) {
	var parameters map[string]jsontext.Value
	var options CommandOptions
	if encoded.Kind() != jsontext.KindBeginObject {
		return nil, options, NewFailure(ErrInvalidParams, "params must be an object")
	}
	if err := json.Unmarshal(encoded, &parameters); err != nil {
		return nil, options, InvalidParameters(err)
	}
	if raw, ok := parameters[CommandMember]; ok {
		var command CommandIn
		if _, err := DecodeRequest(raw, &command); err != nil {
			return nil, options, fmt.Errorf("%s: %w", CommandMember, err)
		}
		if command.Key == "" {
			return nil, options, NewFailure(ErrInvalidParams, "_command.key is required")
		}
		options.IdempotencyKey = command.Key
		options.WaitMs = command.WaitMs
		delete(parameters, CommandMember)
	}
	if len(parameters) == 0 {
		return nil, options, nil
	}
	remaining, err := json.Marshal(parameters, json.Deterministic(true))
	if err != nil {
		return nil, options, InvalidParameters(err)
	}
	return remaining, options, nil
}

func JoinRequest(parameters any, options CommandOptions) (jsontext.Value, error) {
	encoded, err := json.Marshal(parameters)
	if err != nil {
		return nil, err
	}
	var object map[string]jsontext.Value
	if err := json.Unmarshal(encoded, &object); err != nil {
		return nil, err
	}
	if object == nil {
		object = map[string]jsontext.Value{}
	}
	if _, reserved := object[CommandMember]; reserved {
		return nil, NewFailure(ErrInvalidParams, "_command is reserved")
	}
	command, err := options.Command()
	if err != nil {
		return nil, err
	}
	if command != nil {
		if object[CommandMember], err = json.Marshal(command); err != nil {
			return nil, err
		}
	}
	return json.Marshal(object, json.Deterministic(true))
}
