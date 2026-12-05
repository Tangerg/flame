package main

import (
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	planmcp "github.com/Tangerg/flame/sdk/go/plugin/planworkflow/mcp"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "compaction" {
		plugincontract.Publish(plugin.CompactionContract)
		return
	}
	plugincontract.Publish(planmcp.Contract)
}
