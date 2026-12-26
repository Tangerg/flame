// Package question holds what can be asked of a person and what answers it.
package question

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MaximumFields           = 4
	MinimumChoices          = 2
	MaximumChoices          = 4
	MaximumHeaderCharacters = 12
)

// FieldKind says how a Field is answered.
type FieldKind string

const (
	Text   FieldKind = "text"
	Single FieldKind = "single"
	Multi  FieldKind = "multi"
)

func (FieldKind) JSONSchemaEnum() []string {
	return []string{string(Text), string(Single), string(Multi)}
}

// Field is one question.
type Field struct {
	Header      string    `json:"header,omitempty"`
	Prompt      string    `json:"prompt"`
	Kind        FieldKind `json:"kind"`
	Choices     []Choice  `json:"choices,omitempty"`
	AllowCustom bool      `json:"allowCustom,omitzero"`
}

// Choice is one of the answers that a Field offers, known by its label.
type Choice struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// Value answers one Field. The zero Value leaves it unanswered.
type Value struct {
	Chosen []string `json:"chosen,omitempty"`
	Text   string   `json:"text,omitempty"`
}

// FieldError says which of several questions is at fault.
type FieldError struct {
	Index int
	Cause error
}

func (e *FieldError) Error() string { return fmt.Sprintf("question %d: %v", e.Index+1, e.Cause) }
func (e *FieldError) Unwrap() error { return e.Cause }

// Validate checks questions that are asked together.
func Validate(fields []Field) error {
	if len(fields) < 1 || len(fields) > MaximumFields {
		return fmt.Errorf("between 1 and %d questions can be asked together, got %d", MaximumFields, len(fields))
	}
	for index, field := range fields {
		if err := field.validate(); err != nil {
			return &FieldError{Index: index, Cause: err}
		}
	}
	return nil
}

// Accept checks that values holds an answer to each of fields, in their order.
func Accept(fields []Field, values []Value) error {
	if len(values) != len(fields) {
		return fmt.Errorf("%d questions cannot have %d answers", len(fields), len(values))
	}
	for index, field := range fields {
		if err := field.Accept(values[index]); err != nil {
			return &FieldError{Index: index, Cause: err}
		}
	}
	return nil
}

func (f Field) validate() error {
	if strings.TrimSpace(f.Prompt) == "" {
		return errors.New("the prompt is required")
	}
	if utf8.RuneCountInString(f.Header) > MaximumHeaderCharacters {
		return fmt.Errorf("the header must be at most %d characters", MaximumHeaderCharacters)
	}
	switch f.Kind {
	case Text:
		if len(f.Choices) > 0 || f.AllowCustom {
			return errors.New("a text question cannot offer choices")
		}
		return nil
	case Single, Multi:
	default:
		return fmt.Errorf("unknown kind %q", f.Kind)
	}
	if len(f.Choices) < MinimumChoices || len(f.Choices) > MaximumChoices {
		return fmt.Errorf("between %d and %d choices can be offered, got %d", MinimumChoices, MaximumChoices, len(f.Choices))
	}
	for index, choice := range f.Choices {
		if choice.Label == "" || choice.Label != strings.TrimSpace(choice.Label) {
			return fmt.Errorf("choice %d needs a label without surrounding whitespace", index+1)
		}
		if slices.ContainsFunc(f.Choices[:index], func(other Choice) bool { return other.Label == choice.Label }) {
			return fmt.Errorf("choice %q is repeated", choice.Label)
		}
	}
	return nil
}

// Accept checks one answer. A Field can always stay unanswered.
func (f Field) Accept(value Value) error {
	if value.Text != "" {
		if strings.TrimSpace(value.Text) == "" {
			return errors.New("the written answer is blank")
		}
		if f.Kind != Text && !f.AllowCustom {
			return errors.New("only the offered choices are accepted")
		}
	}
	for index, label := range value.Chosen {
		if !slices.ContainsFunc(f.Choices, func(choice Choice) bool { return choice.Label == label }) {
			return fmt.Errorf("choice %q is not offered", label)
		}
		if slices.Contains(value.Chosen[:index], label) {
			return fmt.Errorf("choice %q is repeated", label)
		}
	}
	if f.Kind == Single && len(value.Words()) > 1 {
		return errors.New("only one answer is accepted")
	}
	return nil
}

// Words lists what the person chose and then what the person wrote.
func (v Value) Words() []string {
	words := slices.Clone(v.Chosen)
	if v.Text != "" {
		words = append(words, v.Text)
	}
	return words
}

// CloneAll copies Fields or Values with what they hold.
func CloneAll[T interface{ Clone() T }](items []T) []T {
	if items == nil {
		return nil
	}
	cloned := make([]T, len(items))
	for index, item := range items {
		cloned[index] = item.Clone()
	}
	return cloned
}

func (v Value) Clone() Value {
	v.Chosen = slices.Clone(v.Chosen)
	return v
}

func (v Value) Equal(other Value) bool {
	return v.Text == other.Text && slices.Equal(v.Chosen, other.Chosen)
}

func (f Field) Clone() Field {
	f.Choices = slices.Clone(f.Choices)
	return f
}

func (f Field) Equal(other Field) bool {
	return f.Header == other.Header && f.Prompt == other.Prompt && f.Kind == other.Kind &&
		f.AllowCustom == other.AllowCustom && slices.Equal(f.Choices, other.Choices)
}
