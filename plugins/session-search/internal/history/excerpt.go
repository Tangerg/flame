package history

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const cut = "…"

// Span is a part of a text, counted in UTF-16 units as clients count.
type Span struct{ Start, End int }

type place struct{ word, start, end int }

// Excerpt is the part of a text with the most of the words, on one line. found
// says where they are in it.
func Excerpt(text string, words []string, size int) (excerpt string, found []Span) {
	line := []rune(strings.Join(strings.Fields(norm.NFC.String(text)), " "))
	places := places(line, words)
	start := 0
	if len(places) > 0 {
		start = max(0, min(fullest(places, size*2/3)-size/3, len(line)-size))
	}
	end := min(len(line), start+size)
	excerpt = string(line[start:end])
	if start > 0 {
		excerpt = cut + excerpt
	}
	if end < len(line) {
		excerpt += cut
	}
	at := func(place int) int {
		units := len(utf16.Encode(line[start:place]))
		if start > 0 {
			units++
		}
		return units
	}
	for _, place := range places {
		if place.start < start || place.end > end {
			continue
		}
		span := Span{at(place.start), at(place.end)}
		if last := len(found) - 1; last >= 0 && span.Start <= found[last].End {
			found[last].End = max(found[last].End, span.End)
		} else {
			found = append(found, span)
		}
	}
	return excerpt, found
}

// places are where the index finds the words, each at the beginning of one.
func places(line []rune, words []string) []place {
	var places []place
	folded := fold(line)
	for i, word := range words {
		wanted := fold([]rune(norm.NFC.String(word)))
		for at := 0; at+len(wanted) <= len(folded); at++ {
			begins := at == 0 || !isWordCharacter(folded[at-1]) || isWordByItself(folded[at-1]) || isWordByItself(wanted[0]) || !isWordCharacter(wanted[0])
			if begins && slices.Equal(folded[at:at+len(wanted)], wanted) {
				places = append(places, place{i, at, at + len(wanted)})
			}
		}
	}
	slices.SortFunc(places, func(a, b place) int { return cmp.Compare(a.start, b.start) })
	return places
}

// fullest is where the first stretch of this length with the most words begins.
func fullest(places []place, length int) int {
	var start, most, from int
	inside := make(map[int]int)
	for _, place := range places {
		inside[place.word]++
		for place.start-places[from].start > length {
			if left := places[from].word; inside[left] == 1 {
				delete(inside, left)
			} else {
				inside[left]--
			}
			from++
		}
		if len(inside) > most {
			start, most = places[from].start, len(inside)
		}
	}
	return start
}

// fold drops what the index ignores: the case and the accents of Latin letters.
// It keeps the length, so a place in the folded text is one in the original.
func fold(text []rune) []rune {
	folded := make([]rune, len(text))
	for i, r := range text {
		if parts := norm.NFD.PropertiesString(string(r)).Decomposition(); len(parts) > 0 && parts[0] < utf8.RuneSelf {
			r = rune(parts[0])
		}
		folded[i] = unicode.ToLower(r)
	}
	return folded
}
