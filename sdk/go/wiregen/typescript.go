package wiregen

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

type TypeScript struct{ defs Definitions }

func NewTypeScript(definitions Definitions) *TypeScript {
	return &TypeScript{defs: definitions}
}

func (t *TypeScript) Definition(name string, node *Schema) string {
	if node.Type == SchemaTypeObject && node.Ref == "" && node.AdditionalProps == nil &&
		len(node.Enum) == 0 && len(node.OneOf) == 0 && len(node.AnyOf) == 0 &&
		!slices.ContainsFunc(node.AllOf, func(rule *Schema) bool { return t.TypeOf(rule) != tsUnknown }) {
		return fmt.Sprintf("export interface %s {\n%s}\n\n", name, t.ObjectBody(node, ""))
	}
	return fmt.Sprintf("export type %s = %s;\n\n", name, t.TypeOf(node))
}

func (t *TypeScript) ObjectBody(node *Schema, substitute string) string {
	var out strings.Builder
	for _, name := range slices.Sorted(maps.Keys(node.Properties)) {
		child, ok := node.Properties[name].(*Schema)
		if !ok {
			continue
		}
		rendered := t.TypeOf(child)
		if substitute != "" {
			rendered = substituteType(rendered, substitute)
		}
		fmt.Fprintf(&out, "  %s%s: %s;\n", PropertyKey(name), optionalMark(node, name), rendered)
	}
	return out.String()
}

func (t *TypeScript) branch(unionSchema, variantSchema *Schema) string {
	var fields []string
	for _, name := range discriminatorFirst(unionSchema, variantSchema) {
		unionField, ok := unionSchema.Properties[name].(*Schema)
		if !ok {
			continue
		}
		override := variantSchema.Properties[name]
		if override == false {
			fields = append(fields, PropertyKey(name)+"?: never")
			continue
		}
		rendered := t.TypeOf(unionField)
		if narrowing, ok := override.(*Schema); ok {
			rendered = t.narrow(unionField, narrowing)
		}
		optional := "?"
		if slices.Contains(unionSchema.Required, name) || slices.Contains(variantSchema.Required, name) {
			optional = ""
		}
		fields = append(fields, fmt.Sprintf("%s%s: %s", PropertyKey(name), optional, rendered))
	}
	return "{ " + strings.Join(fields, "; ") + " }"
}

func (t *TypeScript) narrow(baseChild, narrowing *Schema) string {
	if narrowing.Const != nil {
		return Literal(narrowing.Const)
	}
	if len(narrowing.Enum) > 0 {
		return unionOf(QuoteAll(narrowing.Enum))
	}
	frame := t.resolve(baseChild)
	if frame == nil {
		return t.TypeOf(baseChild)
	}
	return t.branch(frame, narrowing)
}

func (t *TypeScript) resolve(node *Schema) *Schema {
	name, ok := strings.CutPrefix(node.Ref, RefPrefix)
	if !ok {
		return nil
	}
	return t.defs[name]
}

// A present field that rules out other fields is the union of two
// shapes: either the first is absent, or the others must be absent.
func excludedFields(condition, consequence *Schema) string {
	if len(condition.Required) != 1 || len(condition.Properties) > 0 || consequence == nil {
		return tsUnknown
	}
	var absent []string
	for _, name := range slices.Sorted(maps.Keys(consequence.Properties)) {
		if consequence.Properties[name] == false {
			absent = append(absent, PropertyKey(name)+"?: never")
		}
	}
	if len(absent) == 0 {
		return tsUnknown
	}
	return fmt.Sprintf("{ %s?: never } | { %s }", PropertyKey(condition.Required[0]), strings.Join(absent, "; "))
}

func (t *TypeScript) TypeOf(node *Schema) string {
	if node.If != nil {
		return excludedFields(node.If, node.Then)
	}
	if len(node.AllOf) > 0 {
		base := *node
		base.AllOf = nil
		parts := []string{t.TypeOf(&base)}
		for _, member := range node.AllOf {
			parts = append(parts, t.TypeOf(member))
		}
		return intersectionOf(parts)
	}
	if node.Const != nil {
		return Literal(node.Const)
	}
	if node.Ref != "" {
		name, _ := strings.CutPrefix(node.Ref, RefPrefix)
		return name
	}
	if len(node.AnyOf) > 0 {
		parts := make([]string, 0, len(node.AnyOf))
		for _, member := range node.AnyOf {
			parts = append(parts, t.TypeOf(member))
		}
		return unionOf(parts)
	}
	if len(node.OneOf) > 0 {
		parts := make([]string, 0, len(node.OneOf))
		for _, member := range node.OneOf {
			if len(node.Properties) > 0 {
				parts = append(parts, t.branch(node, member))
			} else {
				parts = append(parts, t.TypeOf(member))
			}
		}
		return unionOf(parts)
	}
	if len(node.Enum) > 0 {
		return unionOf(QuoteAll(node.Enum))
	}
	return t.keyword(node)
}

func (t *TypeScript) keyword(node *Schema) string {
	switch node.Type {
	case "":
		return tsUnknown
	case SchemaTypeString:
		return "string"
	case SchemaTypeInteger, SchemaTypeNumber:
		return "number"
	case SchemaTypeBoolean:
		return "boolean"
	case SchemaTypeNull:
		return "null"
	case SchemaTypeArray:
		if node.Items == nil {
			return "unknown[]"
		}
		element := t.TypeOf(node.Items)
		if strings.Contains(element, "|") {
			return "(" + element + ")[]"
		}
		return element + "[]"
	case SchemaTypeObject:
		if len(node.Properties) == 0 {
			if child, ok := node.AdditionalProps.(*Schema); ok {
				return "Record<string, " + t.TypeOf(child) + ">"
			}
			return "Record<string, never>"
		}
		var fields []string
		for _, property := range slices.Sorted(maps.Keys(node.Properties)) {
			child, ok := node.Properties[property].(*Schema)
			if !ok {
				continue
			}
			fields = append(fields, fmt.Sprintf("%s%s: %s", PropertyKey(property), optionalMark(node, property), t.TypeOf(child)))
		}
		object := "{ " + strings.Join(fields, "; ") + " }"
		if child, ok := node.AdditionalProps.(*Schema); ok {
			return object + " & Record<string, " + t.TypeOf(child) + ">"
		}
		return object
	default:
		panic("wiregen: no TypeScript type for JSON type " + string(node.Type))
	}
}

func substituteType(rendered, concrete string) string {
	return regexp.MustCompile(`\b`+regexp.QuoteMeta(concrete)+`\b`).ReplaceAllString(rendered, "T")
}

func optionalMark(owner *Schema, property string) string {
	if slices.Contains(owner.Required, property) {
		return ""
	}
	return "?"
}

const (
	tsUnknown = "unknown"
	tsNever   = "never"
)

var identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

func Literal(value any) string {
	encoded, err := json.Marshal(value, jsontext.EscapeForJS(true))
	if err != nil {
		panic(fmt.Errorf("wiregen: invalid typescript literal: %w", err))
	}
	return string(encoded)
}

func PropertyKey(name string) string {
	if identifier.MatchString(name) {
		return name
	}
	return Literal(name)
}

func QuoteAll(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, Literal(value))
	}
	return out
}

func unionOf(parts []string) string {
	var members []string
	for _, part := range parts {
		if part == tsUnknown {
			return tsUnknown
		}
		if part != tsNever && !slices.Contains(members, part) {
			members = append(members, part)
		}
	}
	if len(members) == 0 {
		return tsNever
	}
	return strings.Join(members, " | ")
}

func intersectionOf(parts []string) string {
	var members []string
	for _, part := range parts {
		if part == tsNever {
			return tsNever
		}
		if part == tsUnknown || slices.Contains(members, part) {
			continue
		}
		members = append(members, part)
	}
	if len(members) == 0 {
		return tsUnknown
	}
	if len(members) == 1 {
		return members[0]
	}
	for index, member := range members {
		if strings.Contains(member, "|") {
			members[index] = "(" + member + ")"
		}
	}
	return strings.Join(members, " & ")
}

func discriminatorFirst(unionSchema, variantSchema *Schema) []string {
	names := slices.Sorted(maps.Keys(unionSchema.Properties))
	slices.SortStableFunc(names, func(a, b string) int {
		return boolCompare(isPinned(variantSchema, b), isPinned(variantSchema, a))
	})
	return names
}

func isPinned(branch *Schema, name string) bool {
	pinned, ok := branch.Properties[name].(*Schema)
	return ok && pinned.Const != nil
}

func boolCompare(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}
