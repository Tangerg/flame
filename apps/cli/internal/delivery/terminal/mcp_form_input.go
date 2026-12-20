package terminal

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type mcpFormDraft struct {
	name                               string
	enabled                            bool
	description                        string
	replaceConnection                  bool
	transport                          protocol.MCPTransport
	url                                string
	authorizationMode                  formChange
	authorization                      string
	headersMode                        formChange
	headers                            string
	executable                         protocol.WriteRef
	currentHeaders, currentEnvironment map[string]protocol.SecretState
	arguments                          string
	environmentMode                    formChange
	environment                        string
	workspaceID                        string
	timeoutMS                          string
}

func newMCPFormDraft(mode mcpFormMode, server protocol.MCPServer) mcpFormDraft {
	draft := mcpFormDraft{
		enabled: true, replaceConnection: true, timeoutMS: "30000", transport: protocol.MCPTransportHTTP,
		authorizationMode: formChangeKeep, headersMode: formChangeKeep, environmentMode: formChangeKeep,
	}
	if mode != mcpFormUpdate {
		return draft
	}
	draft.name = server.Name
	draft.enabled = server.Enabled
	draft.description = server.Description
	draft.replaceConnection = false
	draft.transport = server.Connection.Transport
	draft.url = server.Connection.URL
	if exec := server.Connection.Executable; exec != nil {
		draft.executable = protocol.WriteRef{ID: exec.ID, Version: exec.Version}
	}
	draft.workspaceID = server.Connection.WorkspaceID
	draft.currentHeaders = server.Connection.Headers
	draft.currentEnvironment = server.Connection.Env
	draft.timeoutMS = strconv.FormatInt(server.HandshakeMS, 10)
	return draft
}

func (m mcpFormDraft) candidate() (protocol.MCPServerDraft, error) {
	connection, err := m.connection()
	if err != nil {
		return protocol.MCPServerDraft{}, err
	}
	timeout, err := parseMCPTimeout(m.timeoutMS)
	if err != nil {
		return protocol.MCPServerDraft{}, err
	}
	candidate := protocol.MCPServerDraft{
		Name: strings.TrimSpace(m.name), Enabled: m.enabled,
		Description: strings.TrimSpace(m.description), Connection: connection,
		HandshakeMS: timeout,
	}
	return candidate, protocol.ValidateWireTree(candidate)
}

func (m mcpFormDraft) update(original protocol.MCPServer) (protocol.UpdateMCPServerRequest, bool, error) {
	timeout, err := parseMCPTimeout(m.timeoutMS)
	if err != nil {
		return protocol.UpdateMCPServerRequest{}, false, err
	}
	update := protocol.UpdateMCPServerRequest{
		MCPServerTarget: mcp.Target(original),
	}
	enabled := m.enabled
	if enabled != original.Enabled {
		update.Enabled = &enabled
	}
	description := strings.TrimSpace(m.description)
	if description != original.Description {
		update.Description = &description
	}
	if int64(timeout) != original.HandshakeMS {
		update.HandshakeMS = &timeout
	}
	if m.replaceConnection {
		connection, err := m.connection()
		if err != nil {
			return protocol.UpdateMCPServerRequest{}, false, err
		}
		update.Connection = &connection
	}
	changed := update.Enabled != nil || update.Description != nil || update.Connection != nil || update.HandshakeMS != nil
	if !changed {
		return update, false, nil
	}
	return update, changed, protocol.ValidateWireTree(update)
}

func (m mcpFormDraft) connection() (protocol.MCPConnectionWrite, error) {
	connection := protocol.MCPConnectionWrite{Transport: m.transport}
	switch m.transport {
	case protocol.MCPTransportHTTP:
		connection.URL = strings.TrimSpace(m.url)
		authorization, err := mcpAuthorizationChange(m.authorizationMode, m.authorization)
		if err != nil {
			return protocol.MCPConnectionWrite{}, err
		}
		connection.Authorization = authorization
		headers, err := mcpSlots(m.headersMode, m.headers, m.currentHeaders, true)
		if err != nil {
			return protocol.MCPConnectionWrite{}, err
		}
		connection.Headers = headers
	case protocol.MCPTransportStdio:
		if m.executable.ID == "" {
			return connection, errors.New("select an allowed MCP program")
		}
		connection.Executable = &m.executable
		arguments, err := parseMCPArguments(m.arguments)
		if err != nil {
			return protocol.MCPConnectionWrite{}, err
		}
		connection.Args = arguments
		connection.WorkspaceID = m.workspaceID
		environment, err := mcpSlots(m.environmentMode, m.environment, m.currentEnvironment, false)
		if err != nil {
			return protocol.MCPConnectionWrite{}, err
		}
		connection.Env = environment
	}
	return connection, nil
}

func mcpAuthorizationChange(mode formChange, value string) (*protocol.SecretEdit, error) {
	switch mode {
	case formChangeSet:
		return &protocol.SecretEdit{Op: protocol.SecretSet, Value: &value}, nil
	case formChangeClear:
		return &protocol.SecretEdit{Op: protocol.SecretClear}, nil
	case formChangeKeep:
		return nil, nil
	default:
		return nil, mode.Validate()
	}
}

func mcpSlots(mode formChange, text string, current map[string]protocol.SecretState, header bool) (map[string]protocol.SecretEdit, error) {
	if mode == formChangeKeep {
		return nil, nil
	}
	edits := make(map[string]protocol.SecretEdit)
	if mode == formChangeSet {
		values, err := parseMCPStringMap(text)
		if err != nil {
			return nil, err
		}
		for key, value := range values {
			if header {
				key = strings.ToLower(key)
			}
			if _, duplicate := edits[key]; duplicate {
				return nil, errors.New("duplicate HTTP header")
			}
			edits[key] = protocol.SecretEdit{Op: protocol.SecretSet, Value: &value}
		}
	} else if mode != formChangeClear {
		return nil, mode.Validate()
	}
	for key := range current {
		if header {
			key = strings.ToLower(key)
		}
		if _, supplied := edits[key]; !supplied {
			edits[key] = protocol.SecretEdit{Op: protocol.SecretClear}
		}
	}
	return edits, nil
}

// JSON null otherwise decodes as an empty string, which is valid process material.
var mcpFormStringDecoding = json.WithUnmarshalers(json.UnmarshalFromFunc(func(decoder *jsontext.Decoder, value *string) error {
	if decoder.PeekKind() != jsontext.KindString {
		return errors.New("must be a JSON string")
	}
	token, err := decoder.ReadToken()
	if err != nil {
		return err
	}
	*value = token.String()
	return nil
}))

func parseMCPStringMap(value string) (map[string]string, error) {
	var parsed map[string]string
	if err := json.Unmarshal([]byte(value), &parsed, mcpFormStringDecoding); err != nil {
		return nil, err
	}
	if parsed == nil {
		return nil, errors.New("expected a JSON object")
	}
	return parsed, nil
}

func parseMCPArguments(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("enter the complete argument array, or [] for none")
	}
	var arguments []string
	if err := json.Unmarshal([]byte(value), &arguments, mcpFormStringDecoding); err != nil {
		return nil, err
	}
	if arguments == nil {
		return nil, errors.New("expected a JSON argument array")
	}
	return arguments, nil
}

func parseMCPTimeout(text string) (duration.PositiveMilliseconds, error) {
	raw, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil || raw < 1 || raw > duration.MaxMilliseconds {
		return 0, fmt.Errorf("handshake timeout must be between 1 and %d milliseconds", duration.MaxMilliseconds)
	}
	return duration.PositiveMilliseconds(raw), nil
}
