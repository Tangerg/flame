package toolset

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

const (
	discoveryDefaultLimit = 5
	discoveryMaxLimit     = 20
	discoveryCatalogBytes = 6144
	omissionNoticeBytes   = 200
)

// discoveryDescription is static because the tool declarations open the
// provider prompt-cache prefix. The Run's deferred catalog changes whenever an
// integration or plugin does, so it travels in a per-request message instead.
const discoveryDescription = "Find tools by capability or load specific tools from the deferred-tools directory.\n\n" +
	"Use the exact names in the directory when you know them. Otherwise search by action and object, such as edit spreadsheet. " +
	"Only the tools listed as loaded become callable on the next step. Read their parameters before calling them."

const discoverySelectPrefix = "select:"

const builtInGroup = "built-in"

type serverSummary interface{ ServerSummary() string }

func groupRank(source string) int {
	if source == builtInGroup {
		return 0
	}
	return 1
}

type discoveryArgs struct {
	Query string `json:"query" jsonschema:"minLength=1,maxLength=4096" jsonschema_description:"Use select:name1,name2 for up to 20 exact names, or enter keywords such as +spreadsheet edit. A leading + makes a keyword required."`
	Limit *int   `json:"limit,omitzero" jsonschema:"minimum=1,maximum=20" jsonschema_description:"Maximum number of keyword matches to load, from 1 to 20. Defaults to 5 and does not limit an exact selection."`
}

type discoverableTool struct {
	name         string
	headline     string
	source       string
	label        string
	summary      string
	intentTerms  []string
	nameLower    string
	purposeLower string
	detailsLower string
}

type Discovery struct {
	entries []discoverableTool
	byName  map[string]discoverableTool
	inner   toolcontract.Tool
}

var _ toolcontract.Tool = (*Discovery)(nil)

type discoveryResult struct {
	Names   []string `json:"names"`
	Message string   `json:"message"`
}

func newDiscovery(withheld []toolcontract.Tool) (*Discovery, error) {
	if len(withheld) == 0 {
		return nil, errors.New("discovery: withheld Tools are required")
	}
	t := &Discovery{byName: make(map[string]discoverableTool, len(withheld))}
	for _, executable := range withheld {
		ref, err := Identify(executable)
		if err != nil {
			return nil, fmt.Errorf("discovery: resolve Tool identity: %w", err)
		}
		source, label := builtInGroup, builtInGroup
		if server, _, ok := ref.MCP(); ok {
			source, label = server.String(), server.Name().String()
		}
		var summary string
		if described, ok := toolcontract.As[serverSummary](executable); ok {
			summary = described.ServerSummary()
		}
		def := executable.Definition()
		lead, details, _ := strings.Cut(def.Description, "\n")
		purpose := def.Title + "\n" + lead
		e := discoverableTool{
			name:         def.Name,
			headline:     cmp.Or(strings.TrimSpace(lead), def.Title),
			source:       source,
			label:        label,
			summary:      summary,
			intentTerms:  tokenize(def.Name + " " + def.Title),
			nameLower:    strings.ToLower(def.Name),
			purposeLower: strings.ToLower(purpose),
			detailsLower: strings.ToLower(details + "\n" + summary),
		}
		t.entries = append(t.entries, e)
		t.byName[def.Name] = e
	}
	slices.SortFunc(t.entries, func(a, b discoverableTool) int {
		return cmp.Or(
			cmp.Compare(groupRank(a.source), groupRank(b.source)),
			strings.Compare(a.label, b.label),
			strings.Compare(a.source, b.source),
			strings.Compare(a.name, b.name),
		)
	})
	inner, err := toolcontract.NewFunc(
		toolcontract.FuncConfig{
			Name:        string(builtincontract.SearchTools),
			Description: discoveryDescription,
		},
		t.search,
	)
	if err != nil {
		return nil, fmt.Errorf("discovery: build search_tools: %w", err)
	}
	t.inner = inner
	return t, nil
}

func (d *Discovery) Definition() toolcontract.Definition {
	return d.inner.Definition()
}

func (d *Discovery) Unwrap() toolcontract.Tool { return d.inner }

func (d *Discovery) Catalog() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Load any of these %d tools with search_tools before calling them. Copy names exactly, including any suffix.", len(d.entries))
	lastSource := ""
	omitted := 0
	for _, e := range d.entries {
		entry := ", " + e.name
		if e.source != lastSource {
			entry = "\n[" + e.label + "] "
			if e.summary != "" {
				entry += e.summary + " Tools: "
			}
			entry += e.name
		}
		if b.Len()+len(entry)+omissionNoticeBytes > discoveryCatalogBytes {
			omitted++
			continue
		}
		b.WriteString(entry)
		lastSource = e.source
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "\n%d tools are omitted. Search by capability to find them.", omitted)
	}
	return b.String()
}

func (d *Discovery) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	result, err := d.inner.Call(ctx, invocation)
	if err != nil {
		return toolcontract.Result{}, err
	}
	matched, err := decodeDiscoveryResult(result.Output)
	if err != nil {
		return toolcontract.Result{}, err
	}
	result.Output.Content = toolcontract.NewTextOutput(matched.Message).Content
	return result, nil
}

// The result carries the names actually selected after any argument rewrite.
// Repeating a search from the original invocation would advertise a different set.
// An earlier Run's result can name tools that are no longer installed; only
// names this Run still defers are disclosed.
func (d *Discovery) DiscoveryProjection() func(toolcontract.Output) (*chat.ToolDiscoveryResult, error) {
	return func(output toolcontract.Output) (*chat.ToolDiscoveryResult, error) {
		matched, err := decodeDiscoveryResult(output)
		if err != nil {
			return nil, err
		}
		loaded := make([]string, 0, len(matched.Names))
		for _, name := range matched.Names {
			if _, bound := d.byName[name]; bound {
				loaded = append(loaded, name)
			}
		}
		return &chat.ToolDiscoveryResult{Loaded: loaded}, nil
	}
}

func decodeDiscoveryResult(output toolcontract.Output) (discoveryResult, error) {
	var matched discoveryResult
	if err := json.Unmarshal(output.Details, &matched, json.RejectUnknownMembers(true)); err != nil {
		return discoveryResult{}, fmt.Errorf("search_tools: decode selected matches: %w", err)
	}
	return matched, nil
}

func (d *Discovery) search(_ context.Context, args discoveryArgs) (discoveryResult, error) {
	query := strings.TrimSpace(args.Query)
	if query == "" {
		return discoveryResult{}, pluginsdk.DefiniteToolFailure(errEmptyQuery)
	}
	limit := lo.FromPtrOr(args.Limit, discoveryDefaultLimit)

	var matches []discoverableTool
	var missing []string
	if rest, ok := strings.CutPrefix(query, discoverySelectPrefix); ok {
		matches, missing = d.selectByName(rest)
		if len(matches)+len(missing) > discoveryMaxLimit {
			return discoveryResult{}, pluginsdk.DefiniteToolFailure(fmt.Errorf("search_tools: select at most %d tools per call", discoveryMaxLimit))
		}
	} else {
		matches = d.searchByKeyword(query, limit)
	}
	if len(matches) == 0 {
		return discoveryResult{Message: renderNoMatch(query)}, nil
	}

	names := make([]string, len(matches))
	for index, match := range matches {
		names[index] = match.name
	}
	message := renderMatches(matches)
	if len(missing) != 0 {
		message += fmt.Sprintf("\nNot loaded: %q. Check the current directory or search by capability.", missing)
	}
	return discoveryResult{Names: names, Message: message}, nil
}

func (d *Discovery) selectByName(list string) (matches []discoverableTool, missing []string) {
	seen := make(map[string]struct{})
	for name := range strings.SplitSeq(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		if e, ok := d.byName[name]; ok {
			matches = append(matches, e)
		} else {
			missing = append(missing, name)
		}
	}
	return matches, missing
}

type rankedTool struct {
	tool  discoverableTool
	score int
}

func (d *Discovery) searchByKeyword(query string, limit int) []discoverableTool {
	if entry, ok := d.byName[query]; ok {
		return []discoverableTool{entry}
	}
	var terms []string
	for _, word := range strings.Fields(strings.ToLower(query)) {
		switch term := strings.Trim(word, ",.!?\":;()"); term {
		case "", "+", "a", "an", "the", "of", "for", "to", "with", "in", "on", "and":
			continue
		default:
			terms = append(terms, term)
		}
	}
	// Prefer tools that cover the whole request. A shared verb alone should
	// not load unrelated actions when the object also matched elsewhere.
	var hits []rankedTool
	bestCoverage := 0
	for _, e := range d.entries {
		coverage, score := scoreEntry(terms, e)
		if score == 0 || coverage < bestCoverage {
			continue
		}
		if coverage > bestCoverage {
			hits = hits[:0]
			bestCoverage = coverage
		}
		hits = append(hits, rankedTool{tool: e, score: score})
	}
	slices.SortFunc(hits, func(a, b rankedTool) int {
		if a.score != b.score {
			return cmp.Compare(b.score, a.score)
		}
		return strings.Compare(a.tool.name, b.tool.name)
	})
	matches := make([]discoverableTool, min(limit, len(hits)))
	for index := range matches {
		matches[index] = hits[index].tool
	}
	return matches
}

func scoreEntry(terms []string, e discoverableTool) (coverage, score int) {
	for _, term := range terms {
		required := strings.HasPrefix(term, "+")
		term = strings.TrimPrefix(term, "+")
		switch {
		case term == e.nameLower:
			score += 5
		case slices.Contains(e.intentTerms, term):
			score += 4
		case strings.Contains(e.nameLower, term), strings.Contains(e.purposeLower, term):
			score += 2
		case strings.Contains(e.detailsLower, term):
			score++
			continue
		case required:
			return 0, 0
		default:
			continue
		}
		coverage++
	}
	return coverage, score
}

func renderMatches(matches []discoverableTool) string {
	var b strings.Builder
	b.WriteString("Available on the next step:\n")
	for _, m := range matches {
		b.WriteString("  - ")
		b.WriteString(m.name)
		if m.headline != "" {
			b.WriteString(": ")
			b.WriteString(m.headline)
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func renderNoMatch(query string) string {
	return fmt.Sprintf("No tool matched %q. Try broader keywords, or load a tool from the deferred-tools directory with select:name.", query)
}

func tokenize(name string) []string {
	var terms []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			terms = append(terms, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case r == '_' || r == '-' || r == ' ' || r == '.':
			flush()
		case i > 0 && isUpper(r) && !isUpper(runes[i-1]):
			flush()
			cur.WriteRune(r)
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return terms
}

func isUpper(r rune) bool { return r >= 'A' && r <= 'Z' }

func (d *Discovery) ToolRef() tool.Ref {
	ref, _ := tool.BuiltIn(builtincontract.SearchTools)
	return ref
}
