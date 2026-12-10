package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
)

// RequestMetaMember carries RequestMeta inside every request's params object.
const RequestMetaMember = "_meta"

type RequestMeta struct {
	ProtocolVersion    *string             `json:"protocolVersion,omitzero"`
	ClientInfo         *ClientInfo         `json:"clientInfo,omitzero"`
	ClientCapabilities *ClientCapabilities `json:"clientCapabilities,omitzero"`
}

func (m RequestMeta) Clone() RequestMeta {
	if m.ProtocolVersion != nil {
		m.ProtocolVersion = new(*m.ProtocolVersion)
	}
	if m.ClientInfo != nil {
		m.ClientInfo = new(*m.ClientInfo)
	}
	m.ClientCapabilities = m.ClientCapabilities.Clone()
	return m
}

// SplitRequestMeta separates RequestMeta from a request's params object.
func SplitRequestMeta(encoded jsontext.Value) (jsontext.Value, RequestMeta, error) {
	if encoded.Kind() != jsontext.KindBeginObject {
		return encoded, RequestMeta{}, nil
	}
	var parameters map[string]jsontext.Value
	if err := json.Unmarshal(encoded, &parameters); err != nil {
		return nil, RequestMeta{}, InvalidParameters(err)
	}
	raw, found := parameters[RequestMetaMember]
	if !found {
		return encoded, RequestMeta{}, nil
	}
	var meta RequestMeta
	if _, err := DecodeRequest(raw, &meta); err != nil {
		return nil, RequestMeta{}, fmt.Errorf("%s: %w", RequestMetaMember, err)
	}
	delete(parameters, RequestMetaMember)
	if len(parameters) == 0 {
		return nil, meta, nil
	}
	remaining, err := json.Marshal(parameters, json.Deterministic(true))
	if err != nil {
		return nil, RequestMeta{}, InvalidParameters(fmt.Errorf("%s: %w", RequestMetaMember, err))
	}
	return remaining, meta, nil
}

// JoinRequestMeta encodes a request's params object with its RequestMeta.
func JoinRequestMeta(parameters any, meta RequestMeta) (jsontext.Value, error) {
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
	if object[RequestMetaMember], err = json.Marshal(meta); err != nil {
		return nil, err
	}
	return json.Marshal(object, json.Deterministic(true))
}
