package workspace

import (
	"path"
	"strings"
)

// NameQuery finds the paths that contain each of its words, in any letter case.
type NameQuery []string

func NewNameQuery(text string) NameQuery {
	return strings.Fields(strings.ToLower(text))
}

type nameMatch int

// The best match comes first.
const (
	nameStarts nameMatch = iota
	nameContains
	pathContains
	noMatch
)

func (q NameQuery) match(file string) nameMatch {
	file = strings.ToLower(file)
	name := path.Base(file)
	result := nameContains
	for index, word := range q {
		if !strings.Contains(file, word) {
			return noMatch
		}
		// "docs/read" looks for a name in a folder.
		part := word[strings.LastIndexByte(word, '/')+1:]
		switch {
		case !strings.Contains(name, part):
			result = pathContains
		case index == 0 && strings.HasPrefix(name, part):
			result = nameStarts
		}
	}
	return result
}

func (q NameQuery) Matches(file string) bool { return q.match(file) != noMatch }
