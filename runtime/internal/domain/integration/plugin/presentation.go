package plugin

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MaxPresentationTitleBytes = 128
)

// Label is what people read about a package or one of its settings. Title and
// Description are in English, the localized forms go by language tag.
type Label struct {
	Title                 string
	Description           string
	LocalizedTitles       map[string]string
	LocalizedDescriptions map[string]string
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

func (l Label) valid() bool {
	return (l.Title == "" || validTitle(l.Title)) &&
		validTranslations(l.LocalizedTitles, validTitle) &&
		validTranslations(l.LocalizedDescriptions, func(text string) bool { return text != "" && utf8.ValidString(text) })
}

func validTitle(title string) bool {
	return title != "" && len(title) <= MaxPresentationTitleBytes && utf8.ValidString(title)
}

func validTranslations(texts map[string]string, valid func(string) bool) bool {
	for tag, text := range texts {
		if !validTranslationTag(tag) || !valid(text) {
			return false
		}
	}
	return len(texts) <= maxLocales
}
