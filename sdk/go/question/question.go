// Package question holds what can be asked of a person and what answers it.
package question

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Asker is who asks when it is not the model. Its Message goes with all of its
// questions. Without any it only asks for consent.
type Asker struct {
	Name    string `json:"name"`
	Message string `json:"message,omitempty"`
}

// FieldKind says how a Field is answered. Confirm takes one of Yes and No.
type FieldKind string

const (
	Text    FieldKind = "text"
	Confirm FieldKind = "confirm"
	Single  FieldKind = "single"
	Multi   FieldKind = "multi"
)

const (
	Yes = "Yes"
	No  = "No"
)

func (FieldKind) JSONSchemaEnum() []string {
	return []string{string(Text), string(Confirm), string(Single), string(Multi)}
}

// Format narrows what a text answer can be. A date is written as 2027-01-31, and
// a date with its time as 2027-01-31T09:30:00Z.
type Format string

const (
	Number   Format = "number"
	Integer  Format = "integer"
	Email    Format = "email"
	URI      Format = "uri"
	Date     Format = "date"
	DateTime Format = "dateTime"
)

func (Format) JSONSchemaEnum() []string {
	return []string{string(Number), string(Integer), string(Email), string(URI), string(Date), string(DateTime)}
}

// Field is one question. Minimum and Maximum bound a number, the characters of
// any other text, or how many choices are taken.
type Field struct {
	Header      string    `json:"header,omitempty"`
	Prompt      string    `json:"prompt"`
	Description string    `json:"description,omitempty"`
	Kind        FieldKind `json:"kind"`
	Format      Format    `json:"format,omitempty"`
	Choices     []Choice  `json:"choices,omitempty"`
	AllowCustom bool      `json:"allowCustom,omitzero"`
	Required    bool      `json:"required,omitzero"`
	Minimum     *float64  `json:"minimum,omitzero"`
	Maximum     *float64  `json:"maximum,omitzero"`
	// Proposed is the answer to start from.
	Proposed *Value `json:"proposed,omitzero"`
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
func Validate(asker *Asker, fields []Field) error {
	if asker != nil && strings.TrimSpace(asker.Name) == "" {
		return errors.New("the asker needs a name")
	}
	if len(fields) == 0 && (asker == nil || strings.TrimSpace(asker.Message) == "") {
		return errors.New("nothing is asked")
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
	if f.Minimum != nil && f.Maximum != nil && *f.Minimum > *f.Maximum {
		return errors.New("the minimum is above the maximum")
	}
	if f.Format != "" && !slices.Contains(f.Format.JSONSchemaEnum(), string(f.Format)) {
		return fmt.Errorf("unknown format %q", f.Format)
	}
	switch f.Kind {
	case Text, Confirm:
		if len(f.Choices) > 0 || f.AllowCustom {
			return fmt.Errorf("a %s question cannot offer choices", f.Kind)
		}
	case Single, Multi:
		if err := validateChoices(f.Choices); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown kind %q", f.Kind)
	}
	if f.Kind != Text && f.Format != "" {
		return errors.New("only a text question has a format")
	}
	if f.Proposed != nil {
		if err := f.Accept(*f.Proposed); err != nil {
			return fmt.Errorf("the proposed answer: %w", err)
		}
	}
	return nil
}

func validateChoices(choices []Choice) error {
	if len(choices) == 0 {
		return errors.New("no choice is offered")
	}
	for index, choice := range choices {
		if choice.Label == "" || choice.Label != strings.TrimSpace(choice.Label) {
			return fmt.Errorf("choice %d needs a label without surrounding whitespace", index+1)
		}
		if slices.ContainsFunc(choices[:index], func(other Choice) bool { return other.Label == choice.Label }) {
			return fmt.Errorf("choice %q is repeated", choice.Label)
		}
	}
	return nil
}

// Accept checks one answer.
func (f Field) Accept(value Value) error {
	if len(value.Words()) == 0 {
		if f.Required {
			return errors.New("an answer is required")
		}
		return nil
	}
	if value.Text != "" {
		if strings.TrimSpace(value.Text) == "" {
			return errors.New("the written answer is blank")
		}
		if f.Kind != Text && !f.AllowCustom {
			return errors.New("only the offered choices are accepted")
		}
	}
	for index, label := range value.Chosen {
		if !f.offers(label) {
			return fmt.Errorf("choice %q is not offered", label)
		}
		if slices.Contains(value.Chosen[:index], label) {
			return fmt.Errorf("choice %q is repeated", label)
		}
	}
	if f.Kind != Multi && len(value.Words()) > 1 {
		return errors.New("only one answer is accepted")
	}
	if !f.meets(value) {
		return errors.New("expected " + f.Requirement())
	}
	return nil
}

func (f Field) offers(label string) bool {
	if f.Kind == Confirm {
		return label == Yes || label == No
	}
	return slices.ContainsFunc(f.Choices, func(choice Choice) bool { return choice.Label == label })
}

func (f Field) meets(value Value) bool {
	if !f.Format.admits(value.Text) {
		return false
	}
	var size float64
	switch {
	case f.Kind == Multi:
		size = float64(len(value.Words()))
	case f.Format.numeric():
		size, _ = strconv.ParseFloat(strings.TrimSpace(value.Text), 64)
	case f.Kind == Text:
		size = float64(utf8.RuneCountInString(value.Text))
	default:
		return true
	}
	return (f.Minimum == nil || size >= *f.Minimum) && (f.Maximum == nil || size <= *f.Maximum)
}

func (f Format) numeric() bool { return f == Number || f == Integer }

func (f Format) admits(words string) bool {
	words = strings.TrimSpace(words)
	var err error
	switch f {
	case Number, Integer:
		literal := jsontext.Value(words)
		return literal.IsValid() && literal.Kind() == '0' && (f == Number || !strings.ContainsAny(words, ".eE"))
	case Email:
		var address *mail.Address
		address, err = mail.ParseAddress(words)
		return err == nil && address.Address == words
	case URI:
		var address *url.URL
		address, err = url.Parse(words)
		return err == nil && address.IsAbs()
	case Date:
		_, err = time.Parse(time.DateOnly, words)
	case DateTime:
		_, err = time.Parse(time.RFC3339, words)
	}
	return err == nil
}

// Requirement says in a few words what the answer has to be. It is empty when
// any answer will do.
func (f Field) Requirement() string {
	form := map[Format]string{
		Number: "a number", Integer: "a whole number", Email: "an email address", URI: "a URL with its scheme",
		Date: "a date such as 2027-01-31", DateTime: "a date and time such as 2027-01-31T09:30:00Z",
	}[f.Format]
	var unit string
	switch {
	case f.Kind == Multi:
		unit = " choice"
	case f.Kind == Text && !f.Format.numeric():
		unit = " character"
	}
	return strings.Join(slices.DeleteFunc([]string{form, f.extent(unit)}, func(part string) bool { return part == "" }), ", ")
}

func (f Field) extent(unit string) string {
	amount := func(bound float64) string { return strconv.FormatFloat(bound, 'f', -1, 64) }
	counted := func(bound float64) string {
		if unit != "" && bound != 1 {
			return amount(bound) + unit + "s"
		}
		return amount(bound) + unit
	}
	switch low, high := f.Minimum, f.Maximum; {
	case low == nil && high == nil:
		return ""
	case high == nil:
		return "at least " + counted(*low)
	case low == nil:
		return "at most " + counted(*high)
	case *low == *high:
		return counted(*low)
	default:
		return amount(*low) + " to " + counted(*high)
	}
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
	f.Minimum, f.Maximum = clone(f.Minimum), clone(f.Maximum)
	if f.Proposed != nil {
		f.Proposed = new(f.Proposed.Clone())
	}
	return f
}

func (f Field) Equal(other Field) bool {
	return f.Header == other.Header && f.Prompt == other.Prompt && f.Description == other.Description &&
		f.Kind == other.Kind && f.Format == other.Format && f.AllowCustom == other.AllowCustom && f.Required == other.Required &&
		slices.Equal(f.Choices, other.Choices) && equal(f.Minimum, other.Minimum) && equal(f.Maximum, other.Maximum) &&
		(f.Proposed == nil) == (other.Proposed == nil) && (f.Proposed == nil || f.Proposed.Equal(*other.Proposed))
}

func (a *Asker) Clone() *Asker { return clone(a) }

func (a *Asker) Equal(other *Asker) bool { return equal(a, other) }

func clone[T any](value *T) *T {
	if value == nil {
		return nil
	}
	return new(*value)
}

func equal[T comparable](left, right *T) bool {
	return left == right || left != nil && right != nil && *left == *right
}
