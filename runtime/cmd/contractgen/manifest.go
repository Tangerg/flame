package main

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/sdk/go/wiregen"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/delivery/dispatch"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type manifest struct {
	ProtocolVersion     string                        `json:"protocolVersion"`
	Features            []string                      `json:"features"`
	Methods             []methodEntry                 `json:"methods"`
	Notifications       []string                      `json:"notifications"`
	StreamingMethods    []string                      `json:"streamingMethods"`
	HTTPEndpoints       []httpEndpointEntry           `json:"httpEndpoints"`
	Errors              errorRegistry                 `json:"errors"`
	CapabilityPolicy    []capabilityEntry             `json:"capabilityPolicy"`
	RuntimeTopics       []topicEntry                  `json:"runtimeTopics"`
	CarriedShapes       []carriedEntry                `json:"carriedShapes"`
	ResultPresentations []toolResultPresentationEntry `json:"toolResultPresentations"`
	Unions              []unionEntry                  `json:"unions"`
	Constraints         []constraintEntry             `json:"objectConstraints"`
	ValueConstraints    []valueConstraintEntry        `json:"valueConstraints"`
	SystemInvariants    []invariantEntry              `json:"systemInvariants"`
	CanonicalSamples    []sampleEntry                 `json:"canonicalSamples"`
}

type httpEndpointEntry struct {
	Name             string          `json:"name"`
	Kind             string          `json:"kind"`
	Method           string          `json:"method"`
	Path             string          `json:"path"`
	Authentication   string          `json:"authentication"`
	ResponseStatuses []int           `json:"responseStatuses"`
	Response         *wiregen.Schema `json:"response,omitzero"`
}

type methodEntry struct {
	GoName       string   `json:"goName,omitempty"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Operation    string   `json:"operation"`
	Idempotency  string   `json:"idempotency"`
	Pagination   string   `json:"pagination"`
	Errors       []string `json:"errors,omitempty"`
	Features     []string `json:"features,omitempty"`
	Materializes []string `json:"materializes,omitempty"`
}

type errorRegistry struct {
	Types  []errorEntry `json:"types"`
	Inline []string     `json:"inlineStatusTypes"`
}

type errorEntry struct {
	Code     string   `json:"code"`
	RPCCode  int      `json:"rpcCode"`
	Recovery string   `json:"recovery"`
	Scope    string   `json:"scope"`
	Methods  []string `json:"methods,omitempty"`
}

type capabilityEntry struct {
	Method string          `json:"method"`
	Rules  []capabilityRow `json:"rules"`
}

type capabilityRow struct {
	When     []conditionRow `json:"when,omitempty"`
	Requires []string       `json:"requires"`
}

type conditionRow struct {
	Field    string                     `json:"field"`
	Operator delivery.ConditionOperator `json:"operator"`
	Value    string                     `json:"value,omitempty"`
}

type topicEntry struct {
	Type    string   `json:"type"`
	Feature string   `json:"feature,omitempty"`
	Sources []string `json:"sources"`
}

type carriedEntry struct {
	Carrier string          `json:"carrier"`
	Schema  *wiregen.Schema `json:"schema"`
}

type toolResultPresentationEntry struct {
	ToolName string          `json:"toolName"`
	Schema   *wiregen.Schema `json:"schema"`
}

type unionEntry struct {
	Type          string       `json:"type"`
	Discriminator string       `json:"discriminator"`
	Variants      []variantRow `json:"variants"`
	Forbidden     []string     `json:"forbidden,omitempty"`
}

type variantRow struct {
	Tag           string            `json:"tag"`
	Required      []string          `json:"required,omitempty"`
	Optional      []string          `json:"optional,omitempty"`
	AllowedValues []allowedValueRow `json:"allowedValues,omitempty"`
}

type allowedValueRow struct {
	Field  string   `json:"field"`
	Values []string `json:"values"`
}

type constraintEntry struct {
	Type  string          `json:"type"`
	Rules []constraintRow `json:"rules"`
}

type constraintRow struct {
	When          []conditionRow    `json:"when,omitempty"`
	Required      []string          `json:"required,omitempty"`
	RequiredAny   []string          `json:"requiredAny,omitempty"`
	Forbidden     []string          `json:"forbidden,omitempty"`
	AllowedValues []allowedValueRow `json:"allowedValues,omitempty"`
}

type valueConstraintEntry struct {
	Type  string               `json:"type"`
	Rules []valueConstraintRow `json:"rules"`
}

type valueConstraintRow struct {
	Field      string `json:"field"`
	Constraint string `json:"constraint"`
}

type invariantEntry struct {
	Key        string   `json:"key"`
	Why        string   `json:"why"`
	Boundaries []string `json:"boundaries"`
}

func build(walked *schemaSet) (manifest, error) {
	presentations := toolResultPresentations(walked)
	registry := delivery.Contract()
	shapes := dispatch.WireShapes()
	projectedMethods, err := methods(registry)
	if err != nil {
		return manifest{}, err
	}
	routes, err := topics()
	if err != nil {
		return manifest{}, err
	}
	return manifest{
		Features:            protocol.FeatureKeys(),
		Methods:             projectedMethods,
		Notifications:       notificationNames(shapes),
		StreamingMethods:    registry.StreamMethods(),
		HTTPEndpoints:       httpEndpoints(walked),
		Errors:              manifestErrors(registry),
		CapabilityPolicy:    capabilities(registry),
		RuntimeTopics:       routes,
		CarriedShapes:       carriedShapes(shapes, walked),
		ResultPresentations: presentations,
		Unions:              unions(shapes),
		Constraints:         constraints(shapes),
		ValueConstraints:    valueConstraints(shapes),
		SystemInvariants:    systemInvariants(),
		CanonicalSamples:    canonicalSamples(),
	}, nil
}

func httpEndpoints(walked *schemaSet) []httpEndpointEntry {
	contract := runtimehttp.Contract()
	out := make([]httpEndpointEntry, 0, len(contract.Endpoints))
	for _, endpoint := range contract.Endpoints {
		var response *wiregen.Schema
		if endpoint.ResponseType != nil {
			local := walked.walk(endpoint.ResponseType)
			response = &wiregen.Schema{Ref: schemaBundleFile + local.Ref}
		}
		out = append(out, httpEndpointEntry{
			Name:             endpoint.Name,
			Kind:             string(endpoint.Kind),
			Method:           endpoint.Method,
			Path:             endpoint.Path,
			Authentication:   string(endpoint.Authentication),
			ResponseStatuses: slices.Clone(endpoint.ResponseStatuses),
			Response:         response,
		})
	}
	return out
}

func notificationNames(shapes *dispatch.Shapes) []string {
	notifications := shapes.Notifications()
	out := make([]string, 0, len(notifications))
	for _, notification := range notifications {
		out = append(out, notification.Name)
	}
	return out
}

func methods(registry *delivery.Registry) ([]methodEntry, error) {
	names := map[string]bool{}
	metas := registry.Metas()
	out := make([]methodEntry, 0, len(metas))
	for _, meta := range metas {
		if meta.GoName != "" {
			if names[meta.GoName] {
				return nil, fmt.Errorf("duplicate Go binding name %q", meta.GoName)
			}
			names[meta.GoName] = true
		}
		out = append(out, methodEntry{
			GoName:       meta.GoName,
			Name:         meta.Name.String(),
			Kind:         meta.Kind().String(),
			Operation:    meta.Operation().String(),
			Idempotency:  meta.Idempotency().String(),
			Pagination:   meta.Pagination.String(),
			Errors:       meta.ProblemTypes(),
			Features:     meta.Features(),
			Materializes: methodNames(meta.Materializes),
		})
	}
	return out, nil
}

func manifestErrors(registry *delivery.Registry) errorRegistry {
	codes := protocol.ProblemCodes()
	return errorRegistry{
		Types:  errorTypes(registry, codes),
		Inline: mcpStatusProblemTypes(),
	}
}

func mcpStatusProblemTypes() []string {
	values, ok := protocol.WireEnumValues(reflect.TypeFor[protocol.MCPStatusProblemType]())
	if !ok {
		panic("contractgen: MCPStatusProblemType has no registered wire values")
	}
	slices.Sort(values)
	return values
}

func capabilities(registry *delivery.Registry) []capabilityEntry {
	var out []capabilityEntry
	for _, meta := range registry.Metas() {
		if len(meta.CapabilityRules) == 0 {
			continue
		}
		rows := make([]capabilityRow, 0, len(meta.CapabilityRules))
		for _, rule := range meta.CapabilityRules {
			rows = append(rows, capabilityRow{When: conditions(rule.When), Requires: rule.Requires})
		}
		out = append(out, capabilityEntry{Method: meta.Name.String(), Rules: rows})
	}
	return out
}

func conditions(in []delivery.FieldCondition) []conditionRow {
	if len(in) == 0 {
		return nil
	}
	out := make([]conditionRow, 0, len(in))
	for _, condition := range in {
		out = append(out, conditionRow{
			Field: condition.Field, Operator: condition.Operator, Value: condition.Value,
		})
	}
	return out
}

func topics() ([]topicEntry, error) {
	names := protocol.TopicNames()
	sources := make(map[protocol.TopicName][]string)
	for _, change := range invalidation.Resources() {
		topics := delivery.CatalogTopics(change)
		if len(topics) == 0 {
			return nil, fmt.Errorf("catalog change %s has no topic", change)
		}
		for _, topic := range topics {
			if !slices.Contains(names, topic) || slices.Contains(sources[topic], change.String()) {
				return nil, fmt.Errorf("invalid or repeated catalog route from %s to %s", change, topic)
			}
			sources[topic] = append(sources[topic], change.String())
		}
	}
	out := make([]topicEntry, 0, len(names))
	for _, name := range names {
		if len(sources[name]) == 0 {
			return nil, fmt.Errorf("catalog topic %s has no change source", name)
		}
		slices.Sort(sources[name])
		out = append(out, topicEntry{Type: string(name), Feature: topicFeature(string(name)), Sources: sources[name]})
	}
	return out, nil
}

func topicFeature(topic string) string {
	if topic == string(protocol.TopicWorkspace) {
		return protocol.FeatureFileWatch
	}
	return ""
}

func carriedShapes(shapes *dispatch.Shapes, walked *schemaSet) []carriedEntry {
	carried := shapes.Carried()
	out := make([]carriedEntry, 0, len(carried))
	for _, shape := range carried {
		out = append(out, carriedEntry{Carrier: shape.Carrier, Schema: external(walked.walk(shape.GoType))})
	}
	return out
}

func toolResultPresentations(walked *schemaSet) []toolResultPresentationEntry {
	contracts := toolset.PresentationContracts()
	out := make([]toolResultPresentationEntry, 0, len(contracts))
	for _, contract := range contracts {
		out = append(out, toolResultPresentationEntry{
			ToolName: contract.ToolName,
			Schema:   external(walked.walk(contract.ResultType)),
		})
	}
	return out
}

func unions(shapes *dispatch.Shapes) []unionEntry {
	specs := shapes.Unions()
	out := make([]unionEntry, 0, len(specs))
	for _, spec := range specs {
		variants := make([]variantRow, 0, len(spec.Variants))
		for _, variant := range spec.Variants {
			variants = append(variants, variantRow{
				Tag: variant.Tag, Required: variant.Required, Optional: variant.Optional,
				AllowedValues: allowedValues(variant.AllowedValues),
			})
		}
		out = append(out, unionEntry{
			Type: spec.GoType.Name(), Discriminator: spec.Discriminator,
			Variants: variants, Forbidden: spec.Forbidden,
		})
	}
	return out
}

func constraints(shapes *dispatch.Shapes) []constraintEntry {
	specs := shapes.Constraints()
	out := make([]constraintEntry, 0, len(specs))
	for _, spec := range specs {
		rules := make([]constraintRow, 0, len(spec.Rules))
		for _, rule := range spec.Rules {
			rules = append(rules, constraintRow{
				When: conditions(rule.When), Required: rule.Required, RequiredAny: rule.RequiredAny,
				Forbidden:     rule.Forbidden,
				AllowedValues: allowedValues(rule.AllowedValues),
			})
		}
		out = append(out, constraintEntry{Type: spec.GoType.Name(), Rules: rules})
	}
	return out
}

func allowedValues(sets []dispatch.AllowedValueSet) []allowedValueRow {
	out := make([]allowedValueRow, 0, len(sets))
	for _, set := range sets {
		out = append(out, allowedValueRow{Field: set.Field, Values: set.Values})
	}
	return out
}

func valueConstraints(shapes *dispatch.Shapes) []valueConstraintEntry {
	specs := shapes.ValueConstraints()
	out := make([]valueConstraintEntry, 0, len(specs))
	for _, spec := range specs {
		rules := make([]valueConstraintRow, 0, len(spec.Constraints))
		for _, constraint := range spec.Constraints {
			rules = append(rules, valueConstraintRow{
				Field: constraint.Field, Constraint: constraint.String(),
			})
		}
		out = append(out, valueConstraintEntry{Type: spec.GoType.Name(), Rules: rules})
	}
	return out
}

func errorTypes(registry *delivery.Registry, codes map[string]int) []errorEntry {
	byType := make(map[string][]string, len(codes))
	for _, meta := range registry.Metas() {
		for _, problem := range meta.ProblemTypes() {
			byType[problem] = append(byType[problem], meta.Name.String())
		}
	}
	out := make([]errorEntry, 0, len(codes))
	for problemType, code := range codes {
		recovery, declared := protocol.RecoveryFor(problemType)
		if !declared {
			panic("contractgen: problem type " + problemType + " declares no recovery action")
		}
		methods := byType[problemType]
		slices.Sort(methods)
		out = append(out, errorEntry{
			Code: problemType, RPCCode: code, Recovery: string(recovery), Scope: protocol.ProblemScope(problemType),
			Methods: methods,
		})
	}
	slices.SortFunc(out, func(a, b errorEntry) int { return cmp.Compare(a.Code, b.Code) })
	return out
}

func methodNames(names []delivery.Name) []string {
	if len(names) == 0 {
		return nil
	}
	out := make([]string, len(names))
	for index, name := range names {
		out[index] = name.String()
	}
	return out
}
