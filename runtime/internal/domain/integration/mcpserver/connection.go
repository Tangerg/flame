package mcpserver

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/scope/httpguard"
)

type Connection interface {
	Transport() Transport
	validate() error
	clone() Connection
	authorityFields() []string
	sameAs(Connection) bool
}

type Program struct {
	ID      string
	Version string
	Label   string
}

type StdioConnection struct {
	Program              Program
	WorkspaceID          string
	Command              string
	ExecutionEnvironment string
	Args                 []string
	// nil inherits the parent environment; an empty map supplies none. Values are
	// sensitive.
	Env Slots
	Dir string
}

type HTTPConnection struct {
	URL           string
	Authorization secret.Value
	Headers       Slots
}

func (StdioConnection) Transport() Transport { return TransportStdio }
func (HTTPConnection) Transport() Transport  { return TransportStreamableHTTP }

type Slots map[string]secret.Value

func PlainSlots(raw map[string]string) Slots {
	if raw == nil {
		return nil
	}
	slots := make(Slots, len(raw))
	for k, v := range raw {
		slots[k] = secret.Plain(v)
	}
	return slots
}

func (slots Slots) literals() map[string]string {
	if slots == nil {
		return nil
	}
	values := make(map[string]string, len(slots))
	for k, v := range slots {
		values[k] = v.Literal()
	}
	return values
}

func (c StdioConnection) Environment(source Source, name ServerName) ([]string, error) {
	if c.Env == nil {
		return nil, nil
	}
	target := secret.Recipient{InstallationID: source.connector.String(), Release: source.release.String(), Server: name.String(),
		ExecutableID: c.Program.ID, ExecutableVersion: c.Program.Version, Args: c.Args, WorkspaceID: c.WorkspaceID}
	entries := make([]string, 0, len(c.Env))
	for key, value := range c.Env {
		target.Variable = key
		raw, ok := value.Resolve(target)
		if !ok || strings.ContainsRune(raw, 0) {
			return nil, ErrInvalidSecret
		}
		entries = append(entries, key+"="+raw)
	}
	slices.Sort(entries)
	return entries, nil
}

func (c HTTPConnection) Credentials(source Source, name ServerName) (string, map[string]string, error) {
	target := secret.Recipient{InstallationID: source.connector.String(), Release: source.release.String(), Server: name.String(), URL: c.URL, Header: "authorization"}
	auth, ok := c.Authorization.Resolve(target)
	if !ok {
		return "", nil, ErrInvalidSecret
	}
	headers := make(map[string]string, len(c.Headers))
	for k, v := range c.Headers {
		target.Header = k
		value, ok := v.Resolve(target)
		if !ok {
			return "", nil, ErrInvalidSecret
		}
		headers[k] = value
	}
	if err := ValidateHTTPHeaders(auth, headers); err != nil {
		return "", nil, ErrInvalidSecret
	}
	return auth, headers, nil
}

func (s Server) CheckSecrets() error {
	switch c := s.Connection.(type) {
	case HTTPConnection:
		_, _, err := c.Credentials(s.Source, s.Name)
		return err
	case StdioConnection:
		_, err := c.Environment(s.Source, s.Name)
		return err
	}
	return ErrInvalidSecret
}

func (c StdioConnection) validate() error {
	if c.Command == "" {
		return errors.New("command is required for stdio transport")
	}
	return validateProcessConfiguration(c.Command, c.Args, c.Env.literals(), c.Dir)
}

func (c HTTPConnection) validate() error {
	if c.URL == "" {
		return fmt.Errorf("URL is required for streamableHttp transport")
	}
	if _, err := httpguard.ParseEndpoint(c.URL); err != nil {
		return fmt.Errorf("invalid HTTP endpoint: %w", err)
	}
	return ValidateHTTPHeaders(c.Authorization.Literal(), c.Headers.literals())
}

func (c StdioConnection) clone() Connection {
	c.Args = slices.Clone(c.Args)
	c.Env = maps.Clone(c.Env)
	return c
}

func (c HTTPConnection) clone() Connection {
	c.Headers = maps.Clone(c.Headers)
	return c
}

func (c StdioConnection) authorityFields() []string {
	fields := []string{c.Program.ID, c.Program.Version, c.WorkspaceID, c.Command, c.Dir, c.ExecutionEnvironment, strconv.Itoa(len(c.Args))}
	return append(fields, c.Args...)
}

func (c HTTPConnection) authorityFields() []string { return []string{c.URL} }

func (c StdioConnection) sameAs(other Connection) bool {
	o, ok := other.(StdioConnection)
	return ok && c.Program == o.Program && c.WorkspaceID == o.WorkspaceID && c.Command == o.Command && c.ExecutionEnvironment == o.ExecutionEnvironment && c.Dir == o.Dir &&
		slices.Equal(c.Args, o.Args) && (c.Env == nil) == (o.Env == nil) && maps.Equal(c.Env, o.Env)
}

func (c HTTPConnection) sameAs(other Connection) bool {
	o, ok := other.(HTTPConnection)
	return ok && c.URL == o.URL && c.Authorization == o.Authorization && maps.Equal(c.Headers, o.Headers)
}

var (
	ErrInvalidSecret     = errors.New("mcpserver: invalid secret edit or destination")
	ErrEndpointForbidden = errors.New("mcpserver: endpoint is not allowed")
	ErrLaunchForbidden   = errors.New("mcpserver: launch is not allowed")
)

// A nil value in an edit clears the slot. An omitted slot may only
// survive a change that preserves the exact recipient.
type SlotEdit struct{ Value *secret.Value }

type ConnectionChange struct {
	Transport     Transport
	URL           string
	Authorization *SlotEdit
	Headers       map[string]SlotEdit
	Process       StdioConnection
	Environment   map[string]SlotEdit
}

func (change ConnectionChange) Apply(current Connection) (Connection, error) {
	previousHTTP, wasHTTP := current.(HTTPConnection)
	previousProcess, wasProcess := current.(StdioConnection)
	switch change.Transport {
	case TransportStreamableHTTP:
		if len(previousProcess.Env) > 0 {
			return nil, ErrInvalidSecret
		}
		for name := range change.Headers {
			if err := ValidateHTTPHeaders("", map[string]string{name: ""}); err != nil {
				return nil, ErrInvalidSecret
			}
		}
		target := HTTPConnection{URL: change.URL}
		same := wasHTTP && target.URL == previousHTTP.URL
		if change.Authorization == nil {
			if !same && previousHTTP.Authorization.Present() {
				return nil, ErrInvalidSecret
			}
			target.Authorization = previousHTTP.Authorization
		} else if change.Authorization.Value != nil {
			target.Authorization = *change.Authorization.Value
			if !target.Authorization.Present() {
				return nil, ErrInvalidSecret
			}
		} else if current == nil {
			return nil, ErrInvalidSecret
		}
		headers, err := editSlots(previousHTTP.Headers, change.Headers, same, current != nil, strings.ToLower)
		if err != nil {
			return nil, err
		}
		target.Headers = headers
		if err := ValidateHTTPHeaders(target.Authorization.Literal(), headers.literals()); err != nil {
			return nil, errors.Join(ErrInvalidSecret, err)
		}
		if _, err := httpguard.ParseEndpoint(target.URL); err != nil {
			return nil, ErrEndpointForbidden
		}
		return target, nil
	case TransportStdio:
		if previousHTTP.Authorization.Present() || len(previousHTTP.Headers) > 0 {
			return nil, ErrInvalidSecret
		}
		for name := range change.Environment {
			if err := ValidateEnvironment(map[string]string{name: ""}); err != nil {
				return nil, ErrLaunchForbidden
			}
		}
		process := change.Process
		same := wasProcess && slices.Equal(previousProcess.authorityFields(), process.authorityFields())
		env, err := editSlots(previousProcess.Env, change.Environment, same, current != nil, func(name string) string { return name })
		if err != nil {
			return nil, err
		}
		process.Env = env
		if err := process.validate(); err != nil {
			return nil, errors.Join(ErrLaunchForbidden, err)
		}
		return process, nil
	default:
		return nil, errors.New("mcpserver: unsupported transport")
	}
}

func editSlots(previous Slots, edits map[string]SlotEdit, same, exists bool, key func(string) string) (Slots, error) {
	result := make(Slots, len(previous)+len(edits))
	touched := make(map[string]bool, len(edits))
	for name, edit := range edits {
		canonical := key(name)
		if touched[canonical] || name == "" {
			return nil, ErrInvalidSecret
		}
		touched[canonical] = true
		if edit.Value != nil {
			result[canonical] = *edit.Value
		} else if !exists {
			return nil, ErrInvalidSecret
		}
	}
	for name, value := range previous {
		canonical := key(name)
		if touched[canonical] {
			continue
		}
		if !same {
			return nil, ErrInvalidSecret
		}
		result[canonical] = value
	}
	return result, nil
}
