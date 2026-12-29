package toolset

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/scope/agent/interaction"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	skillspec "github.com/Tangerg/scope/skills"
	"github.com/samber/lo"
)

const (
	discoveryDefaultLimit = 5
	discoveryCatalogBytes = 6144
	sourceSummaryBytes    = 160
	omissionNoticeBytes   = 200
)

// discoveryDescription is static because the tool declarations open the
// provider prompt-cache prefix. The Run's deferred catalog changes whenever an
// integration or plugin does, so it travels in a per-request message instead.
const discoveryDescription = "Find and load tools for the next step.\n\n" +
	"Call tools already available to you directly. For other tools, pass names when you know their exact names, or query to search by capability. " +
	"Load only the tools you need together. Check which names were found and read their parameters before calling them."

func groupRank(ref tool.Ref) int {
	if ref.Source().Kind() == tool.BuiltInKind {
		return 0
	}
	return 1
}

type discoverableTool struct {
	ref          tool.Ref
	name         string
	headline     string
	label        string
	summary      string
	intentTerms  []string
	nameLower    string
	titleLower   string
	leadLower    string
	detailsLower string
}

type Discovery struct {
	skillDirectory string
	entries        []discoverableTool
	byName         map[string]discoverableTool
	inner          toolcontract.Tool
}

var (
	_ toolcontract.Tool         = (*Discovery)(nil)
	_ interaction.DiscoveryTool = (*Discovery)(nil)
)

func newDiscovery(withheld []toolcontract.Tool, skillDirectory string) (*Discovery, error) {
	if len(withheld) == 0 {
		return nil, errors.New("discovery: withheld tools are required")
	}
	t := &Discovery{skillDirectory: skillDirectory, byName: make(map[string]discoverableTool, len(withheld))}
	for _, executable := range withheld {
		identity, err := Identify(executable)
		if err != nil {
			return nil, fmt.Errorf("discovery: resolve tool identity: %w", err)
		}
		label, summary := "built-in", ""
		if described, ok := toolcontract.As[sourcedTool](executable); ok {
			label, summary = directoryLine(described.SourceTitle()), directoryLine(described.SourceSummary())
		}
		def := executable.Definition()
		lead, details, _ := strings.Cut(def.Description, "\n")
		e := discoverableTool{
			ref:          identity.Ref,
			name:         def.Name,
			headline:     cmp.Or(strings.TrimSpace(lead), def.Title),
			label:        label,
			summary:      summary,
			intentTerms:  tokenize(def.Name + " " + def.Title),
			nameLower:    strings.ToLower(def.Name),
			titleLower:   strings.ToLower(def.Title),
			leadLower:    strings.ToLower(lead),
			detailsLower: strings.ToLower(details + "\n" + summary),
		}
		t.entries = append(t.entries, e)
		t.byName[def.Name] = e
	}
	slices.SortFunc(t.entries, func(a, b discoverableTool) int {
		return cmp.Or(
			cmp.Compare(groupRank(a.ref), groupRank(b.ref)),
			strings.Compare(a.label, b.label),
			strings.Compare(a.ref.String(), b.ref.String()),
		)
	})
	inner, err := toolcontract.NewFunc(
		toolcontract.FuncConfig{
			Name: string(builtin.SearchTools), Effect: toolcontract.EffectSafe,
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

// directoryLine shortens what a source says about itself to one line of the
// directory.
func directoryLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if len(line) <= sourceSummaryBytes {
		return line
	}
	cut := sourceSummaryBytes - len("…")
	for cut > 0 && !utf8.RuneStart(line[cut]) {
		cut--
	}
	return line[:cut] + "…"
}

// Skill descriptions come from installed packages and workspace files. Keep them
// quoted inside the per-request directory, outside the cached instruction prefix.
func skillDirectory(summaries []skillspec.Summary) string {
	if len(summaries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Available skills (descriptions only). For a matching task, call load_skill by name first.")
	omitted := 0
	for _, summary := range summaries {
		description := strings.ReplaceAll(fmt.Sprintf("%q", summary.Description), "<", "\\u003c")
		entry := "\n- " + summary.Name + " " + description
		// Leave at least half the directory budget for deferred tools.
		if b.Len()+len(entry)+omissionNoticeBytes > discoveryCatalogBytes/2 {
			omitted++
			continue
		}
		b.WriteString(entry)
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "\n%d more skills. Use list_skills for the complete directory.", omitted)
	}
	return b.String()
}

func (d *Discovery) Catalog() string {
	var b strings.Builder
	if d.skillDirectory != "" {
		b.WriteString(d.skillDirectory)
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "Use search_tools to load from these %d tools. Pass exact names, including any suffix, in the names array.", len(d.entries))
	var lastSource tool.Source
	omitted := 0
	for _, e := range d.entries {
		entry := ", " + e.name
		if e.ref.Source() != lastSource {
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
		lastSource = e.ref.Source()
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

func decodeDiscoveryResult(output toolcontract.Output) (builtin.SearchToolsResult, error) {
	var matched builtin.SearchToolsResult
	if err := json.Unmarshal(output.Details, &matched, json.RejectUnknownMembers(true)); err != nil {
		return builtin.SearchToolsResult{}, fmt.Errorf("search_tools: decode selected matches: %w", err)
	}
	return matched, nil
}

func (d *Discovery) search(_ context.Context, args builtin.SearchToolsArguments) (builtin.SearchToolsResult, error) {
	var result builtin.SearchToolsResult
	var matches []discoverableTool
	var missing []string
	query := strings.TrimSpace(args.Query)
	switch {
	case len(args.Names) != 0:
		if args.Query != "" || args.Limit != nil {
			return result, errors.New("search_tools: pass names alone, or query with an optional limit")
		}
		seen := make(map[string]struct{}, len(args.Names))
		for _, name := range args.Names {
			if !tool.ValidModelName(name) {
				return result, errors.New("search_tools: copy one exact tool name per array entry from the directory")
			}
			if _, duplicate := seen[name]; duplicate {
				continue
			}
			seen[name] = struct{}{}
			if entry, ok := d.byName[name]; ok {
				matches = append(matches, entry)
			} else {
				missing = append(missing, name)
			}
		}
	case query != "":
		matches = d.searchByKeyword(query, lo.FromPtrOr(args.Limit, discoveryDefaultLimit))
		if len(matches) == 0 {
			result.Message = fmt.Sprintf("No clear match for %q. Try a more specific action and object in the directory's language, prefix a required word with +, or copy exact tool names.", query)
			return result, nil
		}
	default:
		return result, errors.New("search_tools: supply names or a nonempty query")
	}
	for _, match := range matches {
		result.Names = append(result.Names, match.name)
	}
	result.Message = renderMatches(matches, missing)
	return result, nil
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
	hasRequired := false
	for _, word := range strings.Fields(strings.ToLower(query)) {
		switch term := strings.Trim(word, ",.!?\":;()"); term {
		case "", "+", "a", "an", "the", "of", "for", "to", "with", "in", "on", "and":
			continue
		default:
			hasRequired = hasRequired || strings.HasPrefix(term, "+")
			terms = append(terms, term)
		}
	}
	// Prefer tools that cover the whole request. A shared verb alone should
	// not load unrelated actions when the object also matched elsewhere.
	var hits []rankedTool
	bestCoverage := 1
	for _, e := range d.entries {
		coverage, score := scoreEntry(terms, e)
		if coverage < bestCoverage {
			continue
		}
		if coverage > bestCoverage {
			hits = hits[:0]
			bestCoverage = coverage
		}
		hits = append(hits, rankedTool{tool: e, score: score})
	}
	// A single incidental word from a longer request can match unrelated
	// integrations. Let the caller narrow it before loading any of them.
	if bestCoverage == 1 && len(terms) > 1 && !hasRequired && len(hits) > 1 {
		for _, hit := range hits[1:] {
			if hit.tool.ref.Source() != hits[0].tool.ref.Source() {
				return nil
			}
		}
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
	for index, term := range terms {
		required := strings.HasPrefix(term, "+")
		term = strings.TrimPrefix(term, "+")
		switch {
		case term == e.nameLower:
			score += 5
		case slices.Contains(e.intentTerms, term):
			score += 4
		case containsKeyword(e.nameLower, term), containsKeyword(e.titleLower, term), containsKeyword(e.leadLower, term):
			score += 2
		case required:
			return 0, 0
		// Instructions often mention other tools. They can refine a match,
		// but cannot establish one or satisfy a required keyword.
		case containsKeyword(e.detailsLower, term):
			score++
			continue
		default:
			continue
		}
		// Prefer the requested action over a mention of its status.
		if index == 0 && (strings.HasPrefix(e.titleLower, term+" ") || strings.HasPrefix(e.leadLower, term+" ")) {
			score++
		}
		coverage++
	}
	return coverage, score
}

// Match whole words in lowercased identifiers and English prose ("set" must
// not match "reset"). Keep substring search for scripts without word spaces.
func containsKeyword(text, term string) bool {
	wordByte := func(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' }
	for offset := 0; offset < len(text) && term != ""; {
		index := strings.Index(text[offset:], term)
		if index < 0 {
			return false
		}
		start := offset + index
		end := start + len(term)
		if (start == 0 || !wordByte(text[start-1])) && (end == len(text) || !wordByte(text[end])) {
			return true
		}
		offset = end
	}
	return false
}

func renderMatches(matches []discoverableTool, missing []string) string {
	var b strings.Builder
	if len(matches) > 0 {
		b.WriteString("Available on the next step:\n")
	}
	for _, m := range matches {
		b.WriteString("  - ")
		b.WriteString(m.name)
		if m.headline != "" {
			b.WriteString(": ")
			b.WriteString(m.headline)
		}
		b.WriteByte('\n')
	}
	if len(missing) != 0 {
		fmt.Fprintf(&b, "Not in the deferred directory: %s. Check the tools already available to you or search by capability.", strings.Join(missing, ", "))
	}
	return strings.TrimRight(b.String(), "\n")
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
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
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
