package main

import (
	"os"

	"github.com/Tangerg/flame/packages/go-sdk/plugin"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	planmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/planworkflow/mcp"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "compaction" {
		plugincontract.Publish(plugin.CompactionContract)
		return
	}
	plugincontract.Publish(planmcp.Contract)
}
