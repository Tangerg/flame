package bootstrap

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// toolsFrom reads what a server offers, or the built-in Tools for no server.
func (p *protocolFixture) toolsFrom(ctx context.Context, server string) ([]protocol.Tool, error) {
	var tools []protocol.Tool
	var query protocol.ListToolsRequest
	for {
		page, err := p.query[*protocol.Page[protocol.Tool]](ctx, "tools.list", query)
		if err != nil {
			return nil, err
		}
		for _, tool := range page.Data {
			if tool.Identity.ServerID == server {
				tools = append(tools, tool)
			}
		}
		if page.NextCursor == "" {
			return tools, nil
		}
		query.Cursor = page.NextCursor
	}
}

func (r *poMCPRuntime) toolsFrom(server string) []protocol.Tool {
	r.t.Helper()
	tools, err := r.api.toolsFrom(r.t.Context(), server)
	if err != nil {
		r.t.Fatal(err)
	}
	return tools
}

func (r *poMCPRuntime) awaitTools(server string, ready func([]protocol.Tool) bool) []protocol.Tool {
	r.t.Helper()
	return awaitRuntimeState(r.t, r.t.Context(), r.api, protocol.Topic{Name: protocol.TopicMCP}, "tools of "+server, func(ctx context.Context) ([]protocol.Tool, error) {
		return r.api.toolsFrom(ctx, server)
	}, ready)
}

// awaitTool waits for the Tool that the server calls name.
func (r *poMCPRuntime) awaitTool(server, name string) protocol.Tool {
	r.t.Helper()
	called := func(tool protocol.Tool) bool { return tool.Identity.Name == name }
	tools := r.awaitTools(server, func(tools []protocol.Tool) bool { return slices.ContainsFunc(tools, called) })
	return tools[slices.IndexFunc(tools, called)]
}

func onlyTool(name string) func([]protocol.Tool) bool {
	return func(tools []protocol.Tool) bool { return len(tools) == 1 && tools[0].Identity.Name == name }
}

func toolCount(count int) func([]protocol.Tool) bool {
	return func(tools []protocol.Tool) bool { return len(tools) == count }
}
