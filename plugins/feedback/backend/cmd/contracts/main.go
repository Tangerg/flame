package main

import (
	"fmt"
	"os"

	"github.com/Tangerg/flame/plugins/feedback/backend/observation"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "ratings" {
		fmt.Printf("export const ratings = { positive: %q, negative: %q } as const;\n", observation.Positive, observation.Negative)
		return
	}
	plugincontract.Publish(pluginsdk.FeedbackContract)
}
