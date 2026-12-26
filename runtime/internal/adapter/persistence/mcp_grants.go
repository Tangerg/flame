package persistence

import (
	"context"
	"database/sql"
	"errors"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var grantedLaunch = sqljson.New[launchMaterial]("material")

type launchMaterial struct {
	HTTP    *httpGrant  `json:"http,omitzero"`
	Process *stdioGrant `json:"process,omitzero"`
}

// HTTP field values are octets. JSON strings cannot preserve every admitted credential.
type httpGrant struct {
	URL           string     `json:"url"`
	Authorization grantSlot  `json:"authorization"`
	Headers       grantSlots `json:"headers"`
}

// Without Env a process inherits the parent environment, and an empty one
// supplies none.
type stdioGrant struct {
	Program     mcpserver.Program `json:"program"`
	WorkspaceID string            `json:"workspaceId"`
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Env         grantSlots        `json:"env,omitzero"`
	Dir         string            `json:"dir"`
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
	return &stdioGrant{Program: connection.Program, WorkspaceID: connection.WorkspaceID, Command: connection.Command, Args: connection.Args, Env: encodeGrantSlots(connection.Env), Dir: connection.Dir}
}

func (g stdioGrant) connection(registry secret.Registry) (mcpserver.StdioConnection, error) {
	env, err := g.Env.restore(registry)
	return mcpserver.StdioConnection{Program: g.Program, WorkspaceID: g.WorkspaceID, Command: g.Command, Args: g.Args, Env: env, Dir: g.Dir}, err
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

func newLaunchMaterial(server mcpserver.Server) (launchMaterial, error) {
	if err := server.Validate(); err != nil {
		return launchMaterial{}, err
	}
	switch connection := server.Connection.(type) {
	case mcpserver.HTTPConnection:
		return launchMaterial{HTTP: encodeHTTPGrant(connection)}, nil
	case mcpserver.StdioConnection:
		return launchMaterial{Process: encodeStdioGrant(connection)}, nil
	default:
		return launchMaterial{}, errors.New("mcp: unsupported launch material")
	}
}

func (m *MCPServerStore) OpenGrant(ctx context.Context, owner identity.InstallationID, name mcpserver.Name, token string) (mcpapp.LaunchGrant, bool, error) {
	return scopedPair(ctx, m.db.read, func(ctx context.Context) (mcpapp.LaunchGrant, bool, error) {
		var material launchMaterial
		var proposal *mcpapp.DirectoryIntent
		err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT grant.material, pending.intent
			FROM mcp_launch_grants grant
			LEFT JOIN pending_mcp_directory_changes pending ON pending.invocation = grant.proposal
			WHERE grant.grant_id=? AND grant.connector=? AND grant.server=?`, token, owner.String(), name.String()).
			Scan(grantedLaunch.Into(&material), directoryIntent.OrNull().Into(&proposal))
		if errors.Is(err, sql.ErrNoRows) {
			return mcpapp.LaunchGrant{}, false, nil
		}
		if err != nil {
			return mcpapp.LaunchGrant{}, false, err
		}
		if proposal != nil {
			if err := proposal.Validate(); err != nil {
				return mcpapp.LaunchGrant{}, false, err
			}
		}
		connection, err := material.connection(m.registry)
		if err != nil {
			return mcpapp.LaunchGrant{}, false, err
		}
		return mcpapp.LaunchGrant{Connection: connection, Proposal: proposal}, true, nil
	})
}

func (material launchMaterial) connection(registry secret.Registry) (mcpserver.Connection, error) {
	var connection mcpserver.Connection
	var err error
	switch {
	case material.HTTP != nil && material.Process == nil:
		connection, err = material.HTTP.connection(registry)
	case material.Process != nil && material.HTTP == nil:
		connection, err = material.Process.connection(registry)
	default:
		return nil, errors.New("mcp: invalid stored launch grant")
	}
	if err != nil {
		return nil, err
	}
	return connection, mcpserver.ValidateConnection(connection)
}

func (m *MCPServerStore) settleLaunchGrants(ctx context.Context, intent mcpapp.DirectoryIntent, accepted bool) error {
	db := m.db.connection(ctx)
	if !accepted {
		_, err := db.ExecContext(ctx, `DELETE FROM mcp_launch_grants WHERE proposal=?`, intent.Invocation.ID)
		return err
	}
	connector := intent.Connector.Installation.String()
	if intent.Change.Replacement == nil {
		_, err := db.ExecContext(ctx, `DELETE FROM mcp_launch_grants WHERE connector=? AND server=?`, connector, intent.Change.Name)
		return err
	}
	active := intent.Change.Replacement.LaunchGrant
	var proposal sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT proposal FROM mcp_launch_grants
		WHERE connector=? AND server=? AND grant_id=?`, connector, intent.Change.Name, active).Scan(&proposal); err != nil {
		return err
	}
	if !proposal.Valid {
		return nil
	}
	if proposal.String != intent.Invocation.ID {
		return errors.New("mcp: launch grant belongs to another directory change")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM mcp_launch_grants WHERE connector=? AND server=? AND proposal IS NULL`, connector, intent.Change.Name); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE mcp_launch_grants SET proposal=NULL WHERE grant_id=? AND proposal=?`, active, intent.Invocation.ID)
	return err
}
