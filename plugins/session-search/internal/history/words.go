package history

import (
	"slices"
	"strings"
	"unicode"
)

// Words are the parts of a text between its spaces that hold something to look
// for.
func Words(text string) []string {
	return slices.DeleteFunc(strings.Fields(text), func(word string) bool {
		return !strings.ContainsFunc(word, isWordCharacter)
	})
}

func isWordCharacter(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// Chinese and Japanese put no space between words. Each of their characters is
// a word of the index, and a run of them is a phrase.
func isWordByItself(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

func apart(text string) string {
	var spaced strings.Builder
	spaced.Grow(len(text))
	for _, r := range text {
		if !isWordByItself(r) {
			spaced.WriteRune(r)
			continue
		}
		spaced.WriteByte(' ')
		spaced.WriteRune(r)
		spaced.WriteByte(' ')
	}
	return spaced.String()
}

// expression asks for messages with every word. A word also stands for longer
// ones that begin with it.
func expression(words []string) string {
	phrases := make([]string, len(words))
	for i, word := range words {
		phrases[i] = `"` + strings.ReplaceAll(apart(word), `"`, `""`) + `" *`
	}
	return strings.Join(phrases, " ")
}
