package conversation

import (
	"cmp"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const openingPromptRuneLimit = 400

// OpeningPrompts indexes only the user input that started each Run.
// Later instructions and automatically started Runs have no say in its title.
type OpeningPrompts map[string]string

func (p OpeningPrompts) Include(items []protocol.Item) {
	for i := range items {
		item := &items[i]
		if delivery := item.Body.Delivery; delivery == nil || delivery.Origin != protocol.DeliveryOpening {
			continue
		}
		if _, seen := p[item.RunID]; !seen {
			p[item.RunID] = Abbreviate(openingPrompt(item.Body.Blocks), openingPromptRuneLimit)
		}
	}
}

func openingPrompt(blocks []protocol.Block) string {
	var prompt, files []string
	for _, block := range blocks {
		switch {
		case block.Kind == protocol.BlockText:
			prompt = append(prompt, block.Text)
		case block.Content != nil:
			files = append(files, "@"+cmp.Or(block.Label, block.Content.Name, string(block.Kind)))
		}
	}
	return cmp.Or(strings.TrimSpace(strings.Join(prompt, "\n\n")), strings.Join(files, " "))
}
