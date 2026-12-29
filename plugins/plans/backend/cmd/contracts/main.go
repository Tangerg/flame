package main

import (
	"os"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	plancontract "github.com/Tangerg/flame/sdk/go/plugin/planworkflow"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "compaction" {
		plugincontract.Publish(pluginsdk.CompactionContract)
		return
	}
	plugincontract.Publish(plancontract.Contract)
}
