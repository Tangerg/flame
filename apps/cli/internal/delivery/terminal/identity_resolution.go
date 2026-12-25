package terminal

import (
	"fmt"
	"strings"
)

func resolveByID[T any](items []T, identity, noun string, key func(T) string) (T, error) {
	return resolveUnique(items, identity, noun, "ID", key)
}

func resolveByName[T any](items []T, identity, noun string, key func(T) string) (T, error) {
	return resolveUnique(items, identity, noun, "name", key)
}

func resolveUnique[T any](items []T, identity, noun, field string, key func(T) string) (T, error) {
	var zero T
	for _, item := range items {
		if key(item) == identity {
			return item, nil
		}
	}
	var matches []T
	for _, item := range items {
		if strings.HasPrefix(key(item), identity) {
			matches = append(matches, item)
		}
	}
	switch len(matches) {
	case 0:
		return zero, fmt.Errorf("there is no %s %s", noun, identity)
	case 1:
		return matches[0], nil
	default:
		return zero, fmt.Errorf("%d %ss start with %s, use the full %s", len(matches), noun, identity, field)
	}
}
