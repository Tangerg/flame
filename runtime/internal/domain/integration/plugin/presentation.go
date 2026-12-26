package plugin

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const MaxPresentationTitleBytes = 128

// Label is what people read about a package or one of its settings. Title and
// Description are in English, the localized forms go by language tag.
type Label struct {
	Title                 string            `json:"title,omitzero"`
	Description           string            `json:"description,omitzero"`
	LocalizedTitles       map[string]string `json:"localizedTitles,omitzero"`
	LocalizedDescriptions map[string]string `json:"localizedDescriptions,omitzero"`
}

// Titled gives a label without a title the name that identifies its owner.
func (l Label) Titled(name string) Label {
	l.Title = cmp.Or(l.Title, name)
	return l
}

func (l Label) Mentions(query string) bool {
	texts := slices.AppendSeq([]string{l.Title, l.Description}, maps.Values(l.LocalizedTitles))
	texts = slices.AppendSeq(texts, maps.Values(l.LocalizedDescriptions))
	return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(strings.ToLower(text), query) })
}

func (l Label) clone() Label {
	l.LocalizedTitles = maps.Clone(l.LocalizedTitles)
	l.LocalizedDescriptions = maps.Clone(l.LocalizedDescriptions)
	return l
}

func (l Label) validate() error {
	if l.Title != "" {
		if err := validateTitle(l.Title); err != nil {
			return err
		}
	}
	if err := validateTranslations("title", l.LocalizedTitles, validateTitle); err != nil {
		return err
	}
	return validateTranslations("description", l.LocalizedDescriptions, func(text string) error {
		if text == "" {
			return errors.New("a translation is not empty")
		}
		return nil
	})
}

func validateTitle(title string) error {
	if title == "" || len(title) > MaxPresentationTitleBytes {
		return fmt.Errorf("a title has 1 to %d bytes", MaxPresentationTitleBytes)
	}
	return nil
}

func validateTranslations(what string, texts map[string]string, validate func(string) error) error {
	for _, tag := range slices.Sorted(maps.Keys(texts)) {
		if err := validateTranslationTag(tag); err != nil {
			return fmt.Errorf("localized %s: %w", what, err)
		}
		if err := validate(texts[tag]); err != nil {
			return fmt.Errorf("localized %s %q: %w", what, tag, err)
		}
	}
	return nil
}
