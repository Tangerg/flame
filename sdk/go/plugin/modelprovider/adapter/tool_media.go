package adapter

import (
	"fmt"

	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/media"
)

// textResults prepares request for a protocol that only carries text in the
// results of Tools.
func textResults(request *chat.Request) *chat.Request {
	prepared := *request
	prepared.Messages = make([]chat.Message, 0, len(request.Messages))
	var pictures resultPictures
	for _, message := range request.Messages {
		// Nothing can stand between a call and its results, or between the results.
		if message.Role != chat.RoleTool {
			prepared.Messages = append(prepared.Messages, pictures.taken()...)
		}
		prepared.Messages = append(prepared.Messages, flamemodel.ReplaceResultMedia(message, pictures.take))
	}
	prepared.Messages = append(prepared.Messages, pictures.taken()...)
	return &prepared
}

// resultPictures are pictures that follow their results as input.
type resultPictures struct {
	count int
	parts []chat.Part
}

func (p *resultPictures) take(tool string, value *media.Media) (string, bool) {
	// Few of these protocols take other media as input.
	if value.Type().TopLevel() != media.TopLevelImage {
		return flamemodel.DescribeMedia(value), true
	}
	p.count++
	p.parts = append(p.parts,
		chat.NewTextPart(fmt.Sprintf("[picture %d, from the result of %s]", p.count, tool)),
		chat.NewMediaPart(value))
	return fmt.Sprintf("[picture %d, which follows the results]", p.count), true
}

func (p *resultPictures) taken() []chat.Message {
	if len(p.parts) == 0 {
		return nil
	}
	message := chat.NewUserMessage(p.parts...)
	p.parts = nil
	return []chat.Message{message}
}
