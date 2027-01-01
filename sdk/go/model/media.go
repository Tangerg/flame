package model

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
)

// ReplaceResultMedia puts text in place of the media in the results of Tools for
// which replace returns one. The returned message shares all other content with
// message.
func ReplaceResultMedia(message chat.Message, replace func(tool string, value *media.Media) (text string, ok bool)) chat.Message {
	if message.Role != chat.RoleTool {
		return message
	}
	message.Parts = slices.Clone(message.Parts)
	for index, part := range message.Parts {
		result := *part.ToolResult
		result.Output.Content = slices.Clone(result.Output.Content)
		for position, block := range result.Output.Content {
			if block.Media == nil {
				continue
			}
			if text, ok := replace(result.Name, block.Media); ok {
				result.Output.Content[position] = content.Block{Kind: content.Text, Text: text}
			}
		}
		message.Parts[index].ToolResult = &result
	}
	return message
}

// DescribeMedia is what a model reads in place of media that it cannot be shown.
func DescribeMedia(value *media.Media) string {
	label := cmp.Or(string(value.Type()), "file")
	if value.Name != "" {
		label += " " + strconv.Quote(value.Name)
	}
	switch value.Source.Kind {
	case media.SourceURI:
		return fmt.Sprintf("[%s at %s]", label, value.Source.URI)
	case media.SourceBytes:
		label += fmt.Sprintf(" of %d bytes", len(value.Source.Bytes))
	}
	return "[" + label + " that cannot be shown to you]"
}
