package protocol

import (
	"encoding/json/jsontext"
	"errors"

	"github.com/Tangerg/go-sdk/jsonrpc"
)

const MaximumRPCIDBytes = 256

func EncodeRPCRequest(id jsonrpc.ID, name string, parameters any, options CommandOptions) ([]byte, error) {
	params, err := JoinRequest(parameters, options)
	if err != nil {
		return nil, err
	}
	return jsonrpc.EncodeMessage(&jsonrpc.Request{ID: id, Method: name, Params: params})
}

// A local call has no transport ID. Count the shortest valid one and its
// command metadata without re-encoding the validated business document.
func (members WireMembers) RequestBytes(name string, options CommandOptions) (int, error) {
	id, err := jsonrpc.MakeID("1")
	if err != nil {
		return 0, err
	}
	envelope, err := EncodeRPCRequest(id, name, struct{}{}, options)
	if err != nil {
		return 0, err
	}
	fields := len(members.document) - len("{}")
	if fields > 0 && options.IdempotencyKey != "" {
		fields++
	}
	return len(envelope) + max(0, fields), nil
}

func DecodeRPCMessage(encoded []byte) (jsonrpc.Message, error) {
	// The Runtime also rejects duplicate names and invalid Unicode inside
	// opaque parameters, error data and results.
	if !jsontext.Value(encoded).IsValid() {
		return nil, ErrParseError
	}
	message, err := jsonrpc.DecodeMessage(encoded)
	if err != nil {
		return nil, err
	}
	var id jsonrpc.ID
	switch msg := message.(type) {
	case *jsonrpc.Request:
		if msg.Method == "" {
			return nil, errors.New("JSON-RPC request method is empty")
		}
		if !msg.IsCall() {
			return msg, nil
		}
		id = msg.ID
	case *jsonrpc.Response:
		id = msg.ID
	}
	if value, ok := id.Raw().(string); !ok || value == "" || len(value) > MaximumRPCIDBytes {
		return nil, errors.New("JSON-RPC calls and responses require a bounded nonempty string id")
	}
	return message, nil
}
