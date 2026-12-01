package main

import (
	"fmt"
	"os"

	"github.com/Tangerg/flame/packages/go-sdk/plugin"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/plugins/feedback/backend/observation"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "ratings" {
		fmt.Printf("export const ratings = { positive: %q, negative: %q } as const;\n", observation.Positive, observation.Negative)
		return
	}
	plugincontract.Publish(plugin.FeedbackContract)
}
