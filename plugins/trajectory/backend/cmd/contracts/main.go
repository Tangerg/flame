package main

import (
	"os"

	"github.com/Tangerg/flame/packages/go-sdk/plugin"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "compaction" {
		plugincontract.Publish(plugin.CompactionContract)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "title" {
		plugincontract.Publish(plugin.SessionTitleContract)
		return
	}
	plugincontract.Publish(plugin.SessionMarkdownContract)
}
