package authoring

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MaxLocalAttachments = 16
	MaxMessageTextBytes = 4 << 20
)

// PlacedAttachment records a file occurrence at a byte boundary in the
// message text. The local file and its inline placement have distinct lifetimes.
type PlacedAttachment struct {
	Attachment `json:"file"`
	Offset     int  `json:"offset"`
	SpaceAfter bool `json:"spaceAfter"`
}

type Message struct {
	Text        string             `json:"text"`
	Attachments []PlacedAttachment `json:"attachments"`
}

type AlreadyAttached struct{ Name string }

func (a *AlreadyAttached) Error() string { return a.Name + " is already attached" }

func (m Message) ValidateForSend() error {
	if !m.HasInput() {
		return errors.New("message is empty")
	}
	if len(m.Text) > MaxMessageTextBytes {
		return fmt.Errorf("message text has %d bytes; limit is %d", len(m.Text), MaxMessageTextBytes)
	}
	return m.ValidateDraft()
}

func (m Message) ValidateDraft() error {
	if m.IsEmpty() {
		return errors.New("message is empty")
	}
	ids := make(map[string]struct{}, len(m.Attachments))
	paths := make(map[string]struct{}, len(m.Attachments))
	last, local := 0, 0
	for i, attachment := range m.Attachments {
		if attachment.Offset < last || attachment.Offset > len(m.Text) || attachment.Offset < len(m.Text) && !utf8.RuneStart(m.Text[attachment.Offset]) {
			return fmt.Errorf("message attachment %d: invalid text position", i+1)
		}
		last = attachment.Offset
		if err := attachment.Validate(); err != nil {
			return fmt.Errorf("message attachment %d: %w", i+1, err)
		}
		if (strings.TrimSpace(attachment.Path) == "") == (attachment.DraftRef == "") || (attachment.DraftRef == "") != (attachment.Digest == "") {
			return fmt.Errorf("message attachment %d: expected one file or restored draft reference", i+1)
		}
		if attachment.DraftRef == "" {
			local++
			if local > MaxLocalAttachments {
				return fmt.Errorf("a message can attach at most %d local files", MaxLocalAttachments)
			}
		}
		if _, duplicate := paths[attachment.SourceKey()]; duplicate {
			return &AlreadyAttached{Name: attachment.Name}
		}
		if _, duplicate := ids[attachment.ID]; duplicate {
			return fmt.Errorf("message repeats attachment id %q", attachment.ID)
		}
		ids[attachment.ID] = struct{}{}
		paths[attachment.SourceKey()] = struct{}{}
	}
	return nil
}

func (m Message) Clone() Message {
	m.Attachments = slices.Clone(m.Attachments)
	return m
}

func (m Message) Equal(other Message) bool {
	return m.Text == other.Text && slices.Equal(m.Attachments, other.Attachments)
}

func (m Message) HasTextInput() bool { return strings.TrimSpace(m.Text) != "" }

func (m Message) HasInput() bool { return m.HasTextInput() || len(m.Attachments) != 0 }

func (m Message) IsEmpty() bool { return m.Text == "" && len(m.Attachments) == 0 }

// Join writes messages as one, each in its own paragraph. A file that several
// of them carry stays with the first.
func Join(messages ...Message) Message {
	var joined Message
	for i, message := range messages {
		if i > 0 {
			joined.Text += "\n\n"
		}
		for _, file := range message.Attachments {
			if slices.ContainsFunc(joined.Attachments, func(other PlacedAttachment) bool { return other.SourceKey() == file.SourceKey() }) {
				continue
			}
			file.Offset += len(joined.Text)
			joined.Attachments = append(joined.Attachments, file)
		}
		joined.Text += message.Text
	}
	return joined
}

// WithText replaces the entire plain-text body. An external rewrite or a
// consumed command provides no correspondence to the old insertion points.
func (m Message) WithText(value string) Message {
	out := m.Clone()
	if value != m.Text {
		out.Text = value
		for i := range out.Attachments {
			out.Attachments[i].Offset = 0
			out.Attachments[i].SpaceAfter = true
		}
	}
	return out
}
