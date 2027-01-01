package terminal

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type contextScreens struct {
	screenHost
	service ModelContext
}

func (c *contextScreens) ShowContext(admitted func() bool) {
	id := c.session.Info.ID
	c.reader.show(&readerQuery{
		subject: "the context", available: admitted,
		watch: &protocol.Topic{Name: protocol.TopicTrajectory, SessionID: id},
		read: func(ctx context.Context) (readerDocument, error) {
			measured, err := c.service.MeasureContext(ctx, id)
			if err != nil {
				return readerDocument{}, err
			}
			return contextDocument(measured)
		},
	})
}

func contextDocument(measured protocol.SessionContext) (readerDocument, error) {
	const title = "Context"
	type share struct {
		kind   protocol.ContextKind
		tokens int64
	}
	var shares []share
	var total int64
	for _, part := range measured.Parts {
		tokens, err := strconv.ParseInt(part.Tokens, 10, 64)
		if err != nil {
			return readerDocument{}, fmt.Errorf("size of the %s: %w", part.Kind, err)
		}
		shares, total = append(shares, share{part.Kind, tokens}), total+tokens
	}
	if total == 0 {
		return paragraphDocument(title, "", []string{"This session has no conversation yet."}), nil
	}
	slices.SortStableFunc(shares, func(a, b share) int { return cmp.Compare(b.tokens, a.tokens) })
	table := factTable{columns: []factColumn{{}, {title: "Tokens", number: true}, {title: "Share", number: true}}}
	for _, entry := range shares {
		portion := "<1%"
		if percent := int(math.Round(100 * float64(entry.tokens) / float64(total))); percent > 0 {
			portion = strconv.Itoa(percent) + "%"
		}
		table.rows = append(table.rows, []string{contextKindLabel(entry.kind), compactTokens(strconv.FormatInt(entry.tokens, 10)), portion})
	}
	used := compactTokens(strconv.FormatInt(total, 10))
	if measured.Window != "" {
		used += " of " + compactTokens(measured.Window)
	}
	facts := []string{used + " tokens"}
	if measured.CompactsAt != "" {
		facts = append(facts, "compacted automatically at "+compactTokens(measured.CompactsAt))
	}
	return readerDocument{Title: title, Detail: strings.Join(facts, format.Separator), Sections: []toolSection{table.section("")}}, nil
}

func contextKindLabel(kind protocol.ContextKind) string {
	switch kind {
	case protocol.ContextInstructions:
		return "Instructions"
	case protocol.ContextTools:
		return "Tools and skills"
	case protocol.ContextState:
		return "Goal, plan and running commands"
	case protocol.ContextSummary:
		return "Summary of earlier messages"
	case protocol.ContextReferences:
		return "Added by plugins and hooks"
	case protocol.ContextMessages:
		return "Your messages"
	case protocol.ContextReplies:
		return "Replies"
	case protocol.ContextToolResults:
		return "Tool results"
	}
	return string(kind)
}

func (c *contextScreens) Compact(direction string) error {
	target, err := c.session.Session().StartTarget()
	if err != nil {
		return err
	}
	request := protocol.CompactSessionRequest{
		SessionKey: c.session.Info.Key(), Condition: target.Condition, Direction: strings.TrimSpace(direction),
	}
	if !c.tasks.announcing(c, "compacting the context").admissionMutation(compactionOperation,
		func(ctx context.Context) (struct{}, error) { return struct{}{}, c.service.CompactSession(ctx, request) },
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(c, "compact the context", err)
				return
			}
			c.tell("")
		},
	) {
		return compactionOperation.busy()
	}
	return nil
}
