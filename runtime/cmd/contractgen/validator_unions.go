package main

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/delivery/dispatch"
)

func unionChecks(union dispatch.UnionSpec) []string {
	if union.GoType == nil {
		return nil
	}
	paths := unionPaths(union)
	var checks []string
	for _, variant := range union.Variants {
		checks = append(checks, variantChecks(union, variant, paths)...)
	}
	return checks
}

func variantChecks(
	union dispatch.UnionSpec,
	variant dispatch.VariantSpec,
	paths []string,
) []string {
	applies := fmt.Sprintf("%s.equals(%q, %q)", wireObjectParameter, union.Discriminator, variant.Tag)
	checks := unionBranchChecks(applies, variant.Required, variant.Optional, paths)
	return append(checks, allowedValueChecks(applies, variant.AllowedValues)...)
}

func unionBranchChecks(applies string, required, optional, paths []string) []string {
	allowed := append(slices.Clone(required), optional...)
	checks := make([]string, 0, len(required)+len(paths))
	for _, field := range required {
		checks = append(checks, fmt.Sprintf("requiredWhen(%s, %q, %s)", applies, field, wireObjectParameter))
	}
	for _, field := range paths {
		if slices.Contains(allowed, field) {
			continue
		}
		checks = append(checks, fmt.Sprintf("forbiddenWhen(%s, %q, %s)", applies, field, wireObjectParameter))
	}
	return checks
}

func unionPaths(union dispatch.UnionSpec) []string {
	var paths []string
	for _, variant := range union.Variants {
		for _, field := range append(slices.Clone(variant.Required), variant.Optional...) {
			if field != union.Discriminator && !slices.Contains(paths, field) {
				paths = append(paths, field)
			}
		}
	}
	return paths
}
