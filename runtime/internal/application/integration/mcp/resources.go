package mcp

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
)

// Resource is something that a server offers to read, such as a file or a
// record. It has a URI, or a URITemplate that stands for many of them.
type Resource struct {
	URI         string
	URITemplate string
	Name        string
	Title       string
	Description string
	MediaType   string
	// Size counts bytes. It is zero when the server does not tell.
	Size int64
}

type ResourcePage struct {
	Resources []Resource
	// Next is the cursor of the server for the next page, or empty.
	Next string
}

// ResourceContent is one part of a resource: a text, or Data when that is not nil.
type ResourceContent struct {
	URI       string
	MediaType string
	Text      string
	Data      []byte
}

// Resources lists what a server offers to read. The last page also holds its
// templates.
func (c *Coordinator) Resources(ctx context.Context, name mcpserver.Name, cursor string) (ResourcePage, error) {
	server, err := c.enabledServer(ctx, name)
	if err != nil {
		return ResourcePage{}, err
	}
	return c.connections.Resources(ctx, server, cursor)
}

func (c *Coordinator) ReadResource(ctx context.Context, name mcpserver.Name, uri string) ([]ResourceContent, error) {
	server, err := c.enabledServer(ctx, name)
	if err != nil {
		return nil, err
	}
	return c.connections.ReadResource(ctx, server, uri)
}

func (c *Coordinator) enabledServer(ctx context.Context, name mcpserver.Name) (mcpserver.Server, error) {
	server, found, err := c.connector.Get(ctx, name)
	switch {
	case err != nil:
		return mcpserver.Server{}, fmt.Errorf("mcp: read server %q: %w", name, err)
	case !found:
		return mcpserver.Server{}, ErrUnknownServer
	case !server.Enabled:
		return mcpserver.Server{}, ErrServerDisabled
	default:
		return server, nil
	}
}
