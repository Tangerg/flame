package main

import (
	"os"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "compaction" {
		plugincontract.Publish(pluginsdk.CompactionContract)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "title" {
		plugincontract.Publish(pluginsdk.SessionTitleContract)
		return
	}
	plugincontract.Publish(pluginsdk.SessionMarkdownContract)
}
