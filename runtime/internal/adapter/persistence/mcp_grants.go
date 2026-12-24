package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type launchMaterial struct {
	RemainderMS int64       `json:"remainderMs"`
	HTTP        *httpGrant  `json:"http,omitzero"`
	Process     *stdioGrant `json:"process,omitzero"`
}

// HTTP field values are octets. JSON strings cannot preserve every admitted credential.
type httpGrant struct {
	URL           string     `json:"url"`
	Authorization grantSlot  `json:"authorization"`
	Headers       grantSlots `json:"headers"`
}

// A nil Env inherits the parent environment and an empty one supplies none, so the
// encoding keeps null distinct from {}.
type stdioGrant struct {
	Program              mcpserver.Program `json:"program"`
	WorkspaceID          string            `json:"workspaceId"`
	Command              string            `json:"command"`
	ExecutionEnvironment string            `json:"executionEnvironment"`
	Args                 []string          `json:"args"`
	Env                  grantSlots        `json:"env"`
	Dir                  string            `json:"dir"`
}

type grantSlot struct {
	Reference string `json:"reference,omitzero"`
	Bytes     []byte `json:"bytes,omitzero"`
}

type grantSlots map[string]grantSlot

func encodeGrantSlot(v secret.Value) grantSlot {
	if id := v.ReferenceID(); id != "" {
		return grantSlot{Reference: id}
	}
	return grantSlot{Bytes: []byte(v.Literal())}
}

func (slot grantSlot) restore(registry secret.Registry) (secret.Value, error) {
	if slot.Reference != "" {
		if slot.Bytes != nil {
			return secret.Value{}, mcpserver.ErrInvalidSecret
		}
		return registry.Reference(slot.Reference), nil
	}
	return secret.Plain(string(slot.Bytes)), nil
}

func encodeGrantSlots(values mcpserver.Slots) grantSlots {
	if values == nil {
		return nil
	}
	slots := make(grantSlots, len(values))
	for key, value := range values {
		slots[key] = encodeGrantSlot(value)
	}
	return slots
}

func (slots grantSlots) restore(registry secret.Registry) (mcpserver.Slots, error) {
	if slots == nil {
		return nil, nil
	}
	values := make(mcpserver.Slots, len(slots))
	for key, slot := range slots {
		value, err := slot.restore(registry)
		if err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, nil
}

func encodeStdioGrant(connection mcpserver.StdioConnection) *stdioGrant {
	return &stdioGrant{Program: connection.Program, WorkspaceID: connection.WorkspaceID, Command: connection.Command, ExecutionEnvironment: connection.ExecutionEnvironment, Args: connection.Args, Env: encodeGrantSlots(connection.Env), Dir: connection.Dir}
}

func (g stdioGrant) connection(registry secret.Registry) (mcpserver.StdioConnection, error) {
	env, err := g.Env.restore(registry)
	return mcpserver.StdioConnection{Program: g.Program, WorkspaceID: g.WorkspaceID, Command: g.Command, ExecutionEnvironment: g.ExecutionEnvironment, Args: g.Args, Env: env, Dir: g.Dir}, err
}

func encodeHTTPGrant(connection mcpserver.HTTPConnection) *httpGrant {
	return &httpGrant{URL: connection.URL, Authorization: encodeGrantSlot(connection.Authorization), Headers: encodeGrantSlots(connection.Headers)}
}

func (g httpGrant) connection(registry secret.Registry) (mcpserver.HTTPConnection, error) {
	auth, err := g.Authorization.restore(registry)
	if err != nil {
		return mcpserver.HTTPConnection{}, err
	}
	headers, err := g.Headers.restore(registry)
	return mcpserver.HTTPConnection{URL: g.URL, Authorization: auth, Headers: headers}, err
}

func encodeLaunchMaterial(server mcpserver.Server) ([]byte, error) {
	if err := server.Validate(); err != nil {
		return nil, err
	}
	if server.Source.Origin().Kind() != mcpserver.OriginUser {
		return nil, errors.New("mcp: launch grant requires a user source")
	}
	material := launchMaterial{RemainderMS: int64(server.HandshakeMS) % 1000}
	switch connection := server.Connection.(type) {
	case mcpserver.HTTPConnection:
		material.HTTP = encodeHTTPGrant(connection)
	case mcpserver.StdioConnection:
		material.Process = encodeStdioGrant(connection)
	default:
		return nil, errors.New("mcp: unsupported launch material")
	}
	return json.Marshal(material, json.Deterministic(true), json.FormatNilMapAsNull(true), json.FormatNilSliceAsNull(true))
}

func (m *MCPServerStore) OpenGrant(ctx context.Context, owner identity.InstallationID, name mcpserver.ServerName, token string) (mcpapp.LaunchGrant, bool, error) {
	return scopedPair(ctx, m.db.read, func(ctx context.Context) (mcpapp.LaunchGrant, bool, error) {
		var body []byte
		var intent sql.NullString
		err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT grant.material, pending.intent
			FROM mcp_launch_grants grant
			LEFT JOIN pending_mcp_directory_changes pending ON pending.invocation = grant.proposal
			WHERE grant.grant_id=? AND grant.connector=? AND grant.source_id=`+mcpSourceIDQuery,
			token, owner.String(), string(mcpserver.OriginUser), nil, name.String()).Scan(&body, &intent)
		if errors.Is(err, sql.ErrNoRows) {
			return mcpapp.LaunchGrant{}, false, nil
		}
		if err != nil {
			return mcpapp.LaunchGrant{}, false, err
		}
		var proposal *mcpapp.DirectoryIntent
		if intent.Valid {
			value, err := decodeDirectoryIntent(intent.String)
			if err != nil {
				return mcpapp.LaunchGrant{}, false, err
			}
			proposal = &value
		}
		grant, err := decodeLaunchMaterial(body, name, m.registry)
		if err != nil {
			return mcpapp.LaunchGrant{}, false, err
		}
		grant.Proposal = proposal
		return grant, true, nil
	})
}

func decodeLaunchMaterial(body []byte, name mcpserver.ServerName, registry secret.Registry) (mcpapp.LaunchGrant, error) {
	var material launchMaterial
	if err := json.Unmarshal(body, &material, json.RejectUnknownMembers(true)); err != nil {
		return mcpapp.LaunchGrant{}, err
	}
	var connection mcpserver.Connection
	var err error
	switch {
	case material.HTTP != nil && material.Process == nil:
		connection, err = material.HTTP.connection(registry)
	case material.Process != nil && material.HTTP == nil:
		connection, err = material.Process.connection(registry)
	default:
		return mcpapp.LaunchGrant{}, errors.New("mcp: invalid stored launch grant")
	}
	if err != nil {
		return mcpapp.LaunchGrant{}, err
	}
	if err := (mcpserver.Server{Source: mcpserver.UserSource(), Name: name, Connection: connection}).Validate(); err != nil {
		return mcpapp.LaunchGrant{}, err
	}
	return mcpapp.LaunchGrant{Connection: connection, RemainderMS: material.RemainderMS}, nil
}

func (m *MCPServerStore) settleLaunchGrants(ctx context.Context, intent mcpapp.DirectoryIntent, accepted bool) error {
	db := m.db.connection(ctx)
	if !accepted {
		_, err := db.ExecContext(ctx, `DELETE FROM mcp_launch_grants WHERE proposal=?`, intent.Invocation.ID)
		return err
	}
	source := []any{intent.Connector.Installation.String(), string(mcpserver.OriginUser), nil, intent.Change.Name}
	if intent.Change.Replacement == nil {
		_, err := db.ExecContext(ctx, `DELETE FROM mcp_launch_grants WHERE connector=? AND source_id=`+mcpSourceIDQuery, source...)
		return err
	}
	active := intent.Change.Replacement.LaunchGrant
	var proposal sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT proposal FROM mcp_launch_grants
		WHERE connector=? AND source_id=`+mcpSourceIDQuery+` AND grant_id=?`, append(source, active)...).Scan(&proposal); err != nil {
		return err
	}
	if !proposal.Valid {
		return nil
	}
	if proposal.String != intent.Invocation.ID {
		return errors.New("mcp: launch grant belongs to another directory change")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM mcp_launch_grants WHERE connector=? AND source_id=`+mcpSourceIDQuery+` AND proposal IS NULL`, source...); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE mcp_launch_grants SET proposal=NULL WHERE grant_id=? AND proposal=?`, active, intent.Invocation.ID)
	return err
}
