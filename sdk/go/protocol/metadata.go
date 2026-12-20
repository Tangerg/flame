package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
)

// RequestMetaMember carries RequestMeta inside every request's params object.
const RequestMetaMember = "_meta"

type RequestMeta struct {
	ClientInfo         *ClientInfo         `json:"clientInfo,omitzero"`
	ClientCapabilities *ClientCapabilities `json:"clientCapabilities,omitzero"`
}

func (m RequestMeta) Clone() RequestMeta {
	if m.ClientInfo != nil {
		m.ClientInfo = new(*m.ClientInfo)
	}
	m.ClientCapabilities = m.ClientCapabilities.Clone()
	return m
}

const CommandMember = "_command"

type CommandIn struct {
	Key string `json:"key"`
}

// SplitRequest separates transport metadata before the operation validates and fingerprints the business input.
func SplitRequest(encoded jsontext.Value) (jsontext.Value, CallMetadata, error) {
	var parameters map[string]jsontext.Value
	var options CallMetadata
	if encoded.Kind() != jsontext.KindBeginObject {
		return nil, options, NewFailure(ErrInvalidParams, "params must be an object")
	}
	if err := json.Unmarshal(encoded, &parameters); err != nil {
		return nil, options, InvalidParameters(err)
	}
	if raw, ok := parameters[RequestMetaMember]; ok {
		if _, err := DecodeRequest(raw, &options.RequestMeta); err != nil {
			return nil, options, fmt.Errorf("%s: %w", RequestMetaMember, err)
		}
		delete(parameters, RequestMetaMember)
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

func JoinRequest(parameters any, meta RequestMeta, key string) (jsontext.Value, error) {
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
	if meta.ClientInfo != nil || meta.ClientCapabilities != nil {
		if object[RequestMetaMember], err = json.Marshal(meta); err != nil {
			return nil, err
		}
	}
	if key != "" {
		if err := ValidateIdempotencyKey(key); err != nil {
			return nil, err
		}
		if object[CommandMember], err = json.Marshal(CommandIn{Key: key}); err != nil {
			return nil, err
		}
	}
	return json.Marshal(object, json.Deterministic(true))
}
