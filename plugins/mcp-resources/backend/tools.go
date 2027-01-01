package main

import (
	"context"
	"errors"
	"path"
	"strings"
	"sync"

	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/pagination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const (
	listDescription = "List what the connected MCP servers offer to read.\n\n" +
		"A resource can be a file, a record, a page of documentation or anything else. An entry with a uri_template stands for many of them. Replace each {variable} to get a URI."

	readDescription = "Read a resource of an MCP server.\n\n" +
		"Take the URI from mcp_list_resources, or from a link in the result of one of the server's tools."
)

type listArgs struct {
	Server string `json:"server,omitzero" jsonschema_description:"Server to list. Omit to list every connected one."`
	Cursor string `json:"cursor,omitzero" jsonschema_description:"The next_cursor of this server from an earlier answer. Omit to start at the beginning."`
}

type listing struct {
	Servers []offer `json:"servers"`
}

type offer struct {
	Server     string                 `json:"server"`
	Resources  []protocol.MCPResource `json:"resources"`
	NextCursor string                 `json:"nextCursor,omitzero"`
	Problem    string                 `json:"problem,omitzero"`
}

type readArgs struct {
	Server string `json:"server" jsonschema:"minLength=1" jsonschema_description:"Server that offers the resource."`
	URI    string `json:"uri" jsonschema:"minLength=1" jsonschema_description:"Complete URI of the resource."`
}

type reader struct{ runtime *runtimeclient.Client }

func (r reader) tools() ([]pluginsdk.Tool, error) {
	list, listErr := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: "mcp_list_resources", Title: "List MCP resources", Description: listDescription}, r.list)
	read, readErr := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: "mcp_read_resource", Title: "Read an MCP resource", Description: readDescription}, r.read)
	return []pluginsdk.Tool{list, read}, errors.Join(listErr, readErr)
}

func (r reader) list(ctx context.Context, input listArgs) (listing, error) {
	if input.Server != "" {
		found, err := r.offerOf(ctx, input.Server, input.Cursor)
		return listing{Servers: []offer{found}}, err
	}
	if input.Cursor != "" {
		return listing{}, errors.New("a cursor belongs to one server, so name that server as well")
	}
	servers, err := r.servers(ctx)
	if err != nil {
		return listing{}, err
	}
	offers := make([]offer, len(servers))
	var asking sync.WaitGroup
	for at, server := range servers {
		asking.Go(func() {
			found, err := r.offerOf(ctx, server, "")
			if err != nil {
				found.Problem = err.Error()
			}
			offers[at] = found
		})
	}
	asking.Wait()
	result := listing{Servers: []offer{}}
	for _, found := range offers {
		if len(found.Resources) > 0 || found.NextCursor != "" || found.Problem != "" {
			result.Servers = append(result.Servers, found)
		}
	}
	return result, ctx.Err()
}

func (r reader) servers(ctx context.Context) ([]string, error) {
	var names []string
	var pages pagination.Traversal
	for done := false; !done; done = pages.Cursor() == "" {
		page, err := r.runtime.ListMCPServers(ctx, protocol.ListMCPServersRequest{PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}})
		if err != nil {
			return nil, err
		}
		for _, server := range page.Data {
			if server.Enabled {
				names = append(names, server.Name)
			}
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return nil, err
		}
	}
	return names, nil
}

func (r reader) offerOf(ctx context.Context, server, from string) (offer, error) {
	found := offer{Server: server, Resources: []protocol.MCPResource{}}
	part, err := r.runtime.ListMCPResources(ctx, protocol.ListMCPResourcesRequest{Server: server, From: from})
	if err == nil {
		found.Resources, found.NextCursor = part.Resources, part.Next
	}
	return found, err
}

// read returns a resource as it is. Runtime decides which of its files the model
// can see, and people can open every one of them.
func (r reader) read(ctx context.Context, input readArgs) (toolcontract.Output, error) {
	resource, err := r.runtime.ReadMCPResource(ctx, protocol.ReadMCPResourceRequest{Server: input.Server, URI: input.URI})
	if err != nil {
		return toolcontract.Output{}, err
	}
	return assemble(resource.Contents), nil
}

func assemble(parts []protocol.MCPResourceContent) toolcontract.Output {
	var output toolcontract.Output
	for _, part := range parts {
		var text string
		if len(parts) > 1 {
			text = "[" + part.URI + "]\n"
		}
		if part.Text != nil {
			text += *part.Text
		}
		if text != "" {
			if len(output.Content) > 0 {
				text = "\n\n" + text
			}
			output.Content = append(output.Content, content.Block{Kind: content.Text, Text: text})
		}
		if len(part.Data) > 0 {
			output.Content = append(output.Content, content.Block{Kind: content.Media, Media: file(part)})
		}
	}
	if len(output.Content) == 0 {
		return toolcontract.NewTextOutput("The resource is empty.")
	}
	return output
}

func file(part protocol.MCPResourceContent) *media.Media {
	declared := part.MediaType
	if _, err := media.ParseType(declared); err != nil {
		declared = ""
	}
	location, _, _ := strings.Cut(part.URI, "?")
	return &media.Media{MIME: declared, Name: path.Base(location), Source: media.Source{Kind: media.SourceBytes, Bytes: part.Data}}
}
