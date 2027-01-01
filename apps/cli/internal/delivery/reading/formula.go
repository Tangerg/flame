package reading

import (
	"strings"
	"unicode"

	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/ui/core/text"
	"golang.org/x/text/unicode/norm"
)

// formula turns TeX as models write it into the TeX that latex can draw. latex
// owns every symbol and the space around it. It gives each script a row of its
// own and does not know \left, \text or accents.
type formula struct {
	source string
	at     int
	glyphs latex.Glyphs
	// inline keeps the formula on one row, for the middle of a sentence.
	inline bool
	failed bool
}

// A script that has no small characters keeps its sign on one row. latex
// refuses both signs as text, so they pass through it as these.
const (
	raisedSign  = "\uE000"
	loweredSign = "\uE001"
)

var (
	signs = strings.NewReplacer(raisedSign, "^", loweredSign, "_")

	superscripts = smallForms("0⁰1¹2²3³4⁴5⁵6⁶7⁷8⁸9⁹+⁺−⁻=⁼(⁽)⁾aᵃbᵇcᶜdᵈeᵉfᶠgᵍhʰiⁱjʲkᵏlˡmᵐnⁿoᵒpᵖrʳsˢtᵗuᵘvᵛwʷxˣyʸzᶻTᵀNᴺMᴹKᴷRᴿHᴴ⊤ᵀ∘°′′**∗*")
	subscripts   = smallForms("0₀1₁2₂3₃4₄5₅6₆7₇8₈9₉+₊−₋=₌(₍)₎aₐeₑhₕiᵢjⱼkₖlₗmₘnₙoₒpₚrᵣsₛtₜuᵤvᵥxₓ")

	spelledAs = map[string]string{
		`\le`: `\leq`, `\ge`: `\geq`, `\land`: `\wedge`, `\lor`: `\vee`, `\lnot`: `\neg`, `\gets`: `\leftarrow`,
		`\iff`: `\Longleftrightarrow`, `\implies`: `\Longrightarrow`, `\impliedby`: `\Longleftarrow`,
		`\lvert`: `\vert`, `\rvert`: `\vert`, `\lVert`: `\Vert`, `\rVert`: `\Vert`, `\>`: `\:`, `\setminus`: "∖",
		`\triangle`: "△", `\square`: "□", `\Box`: "□", `\blacksquare`: "■", `\qed`: "∎",
		`\argmax`: `\operatorname{argmax}`, `\argmin`: `\operatorname{argmin}`, `\bmod`: `\operatorname{mod}`,
		`\mathrm`: `\mathregular`, `\boldsymbol`: `\mathbf`, `\bm`: `\mathbf`,
	}
	accents = map[string]string{
		`\hat`: "\u0302", `\widehat`: "\u0302", `\tilde`: "\u0303", `\widetilde`: "\u0303", `\bar`: "\u0304",
		`\overline`: "\u0304", `\dot`: "\u0307", `\ddot`: "\u0308", `\check`: "\u030C", `\vec`: "\u20D7",
	}
	blackboard = map[string]string{"C": "ℂ", "E": "𝔼", "F": "𝔽", "N": "ℕ", "P": "ℙ", "Q": "ℚ", "R": "ℝ", "Z": "ℤ", "1": "𝟙"}
	roots      = map[string]string{"": "√", "2": "√", "3": "∛", "4": "∜"}
)

func smallForms(pairs string) map[rune]rune {
	forms, runes := map[rune]rune{}, []rune(pairs)
	for i := 0; i < len(runes); i += 2 {
		forms[runes[i]] = runes[i+1]
	}
	return forms
}

// formulaRow writes a formula on one row, or reports that it cannot.
func formulaRow(source string, glyphs latex.Glyphs) (string, bool) {
	f := formula{source: source, glyphs: glyphs, inline: true}
	row := f.rendered(f.until(0))
	return signs.Replace(row), !f.failed && row != ""
}

// until reads up to the closing brace of a group, or to the end.
func (f *formula) until(closing byte) string {
	var out strings.Builder
	last := ""
	for {
		start := f.at
		f.skipSpace()
		if f.at == len(f.source) {
			f.failed = f.failed || closing != 0
			break
		}
		if c := f.source[f.at]; closing != 0 && c == closing {
			f.at++
			break
		} else if c == '^' || c == '_' {
			last = f.scripted(last)
			continue
		}
		out.WriteString(last)
		out.WriteString(f.source[start:f.at])
		last = f.atom()
	}
	out.WriteString(last)
	return out.String()
}

func (f *formula) skipSpace() {
	for f.at < len(f.source) && strings.IndexByte(" \t\r\n", f.source[f.at]) >= 0 {
		f.at++
	}
}

func (f *formula) atom() string {
	switch f.source[f.at] {
	case '{':
		f.at++
		return "{" + f.until('}') + "}"
	case '\\':
		return f.macro()
	}
	start := f.at
	f.at = text.NextCluster(f.source, start)
	return f.source[start:f.at]
}

func (f *formula) argument() string {
	f.skipSpace()
	if f.at == len(f.source) {
		f.failed = true
		return ""
	}
	if f.source[f.at] == '{' {
		f.at++
		return f.until('}')
	}
	return f.atom()
}

func (f *formula) name() string {
	start := f.at
	f.at++
	for f.at < len(f.source) && unicode.IsLetter(rune(f.source[f.at])) {
		f.at++
	}
	if f.at == start+1 && f.at < len(f.source) {
		f.at = text.NextCluster(f.source, f.at)
	}
	return f.source[start:f.at]
}

func (f *formula) macro() string {
	name := f.name()
	switch name {
	case `\frac`, `\dfrac`, `\tfrac`, `\cfrac`:
		over, under := f.argument(), f.argument()
		if f.inline {
			return f.ratio(over, under)
		}
		drawn := `\frac{` + over + `}{` + under + `}`
		if f.multiplies() {
			drawn += `\,`
		}
		return drawn
	case `\sqrt`:
		return f.root()
	case `\text`, `\textrm`, `\textnormal`, `\mbox`:
		return `\textregular` + f.verbatim()
	case `\left`, `\right`, `\middle`, `\big`, `\Big`, `\bigg`, `\Bigg`, `\bigl`, `\bigr`, `\Bigl`, `\Bigr`, `\biggl`, `\biggr`:
		f.skipSpace()
		if f.at < len(f.source) && f.source[f.at] == '.' {
			f.at++
		}
		return ""
	case `\displaystyle`, `\textstyle`, `\limits`, `\nolimits`, `\nonumber`, `\notag`:
		return ""
	case `\label`:
		f.verbatim()
		return ""
	case `\tag`:
		return `\qquad(` + f.argument() + ")"
	case `\pmod`:
		return `\quad(\operatorname{mod} ` + f.argument() + ")"
	case `\boxed`:
		return "{" + f.argument() + "}"
	case `\operatorname`:
		if f.at < len(f.source) && f.source[f.at] == '*' {
			f.at++
		}
		return name
	case `\mathbb`:
		letter := f.argument()
		if double := blackboard[letter]; double != "" && !f.glyphs.Plain {
			return double
		}
		return `\mathbb{` + letter + "}"
	}
	if mark := accents[name]; mark != "" {
		return f.accented(mark, f.argument())
	}
	if other := spelledAs[name]; other != "" {
		return other
	}
	return name
}

// verbatim reads a braced argument whose spaces count.
func (f *formula) verbatim() string {
	f.skipSpace()
	start, depth := f.at, 0
	for ; f.at < len(f.source); f.at++ {
		switch f.source[f.at] {
		case '{':
			depth++
		case '}':
			depth--
		}
		if depth == 0 {
			f.at++
			return f.source[start:f.at]
		}
	}
	f.failed = true
	return ""
}

func (f *formula) scripted(base string) string {
	var raised, lowered string
	for f.skipSpace(); f.at < len(f.source); f.skipSpace() {
		if f.source[f.at] == '^' && raised == "" {
			f.at++
			raised = f.argument()
		} else if f.source[f.at] == '_' && lowered == "" {
			f.at++
			lowered = f.argument()
		} else {
			break
		}
	}
	operator := base != "" && f.operator(base)
	if !f.inline && operator && f.limits(base) {
		return withScripts(base, lowered, raised)
	}
	small := ""
	if lowered != "" {
		if row, ok := f.small(lowered, subscripts, loweredSign); ok {
			small, lowered = row, ""
		}
	}
	if raised != "" && lowered == "" {
		if row, ok := f.small(raised, superscripts, raisedSign); ok {
			small, raised = small+row, ""
		}
	}
	if strings.ContainsAny(small, raisedSign+loweredSign) && f.multiplies() {
		small += " "
	}
	if small != "" && operator {
		base = `\operatorname{` + f.rendered(base) + small + "}"
	} else if small != "" {
		base = "{" + base + `\textregular{` + small + "}}"
	}
	return withScripts(base, lowered, raised)
}

func withScripts(base, lowered, raised string) string {
	if lowered != "" {
		base += "_{" + lowered + "}"
	}
	if raised != "" {
		base += "^{" + raised + "}"
	}
	return base
}

// small writes a script on the row of its base. A word reads better in its own
// size, and in a display latex can set it lower or higher.
func (f *formula) small(source string, forms map[rune]rune, sign string) (string, bool) {
	kept := formula{source: source, glyphs: f.glyphs, inline: true}
	row := kept.rendered(kept.until(0))
	if kept.failed {
		f.failed = f.failed || f.inline
		return "", false
	}
	if !f.glyphs.Plain {
		row = strings.ReplaceAll(row, " ", "")
	}
	letters := strings.IndexFunc(row, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
	if !f.glyphs.Plain && (!letters || len(row) < 3) {
		complete := true
		formed := strings.Map(func(r rune) rune {
			form, ok := forms[r]
			complete = complete && ok
			return form
		}, row)
		if complete {
			return formed, true
		}
	}
	if !f.inline {
		return "", false
	}
	if !letters && !factor(row) {
		row = "(" + strings.TrimSuffix(strings.TrimPrefix(row, "("), ")") + ")"
	}
	return escaped(sign + row), true
}

func (f *formula) ratio(over, under string) string {
	above, below := f.rendered(over), f.rendered(under)
	if terms(above) {
		above = "(" + above + ")"
	}
	if !factor(below) {
		below = "(" + below + ")"
	}
	row := above + "/" + below
	if f.multiplies() {
		row = "(" + row + ")"
	}
	return `\textregular{` + escaped(row) + "}"
}

func (f *formula) root() string {
	index := ""
	if f.skipSpace(); f.at < len(f.source) && f.source[f.at] == '[' {
		f.at++
		index = f.until(']')
	}
	under := f.argument()
	if !f.inline {
		if index != "" {
			index = "[" + index + "]"
		}
		return `\sqrt` + index + "{" + under + "}"
	}
	sign, known := roots[index]
	if !known || f.glyphs.Plain && index != "" {
		f.failed = true
	}
	if f.glyphs.Plain {
		sign = f.glyphs.Radical
	}
	row := f.rendered(under)
	if f.glyphs.Plain || !factor(row) {
		row = "(" + row + ")"
	}
	return `\textregular{` + escaped(sign+row) + "}"
}

func (f *formula) accented(mark, source string) string {
	row := f.rendered(source)
	if row != "" && text.NextCluster(row, 0) == len(row) && !f.glyphs.Plain {
		return "{" + norm.NFC.String(row+mark) + "}"
	}
	if mark == accents[`\overline`] && !f.inline {
		return `\overline{` + source + "}"
	}
	f.failed = true
	return ""
}

// rendered is the only row of a part.
func (f *formula) rendered(source string) string {
	drawn := latex.Render(source, latex.Look{Glyphs: f.glyphs})
	lines := drawn.Lines()
	if drawn.Err() != nil || len(lines) > 1 {
		f.failed = true
		return ""
	}
	if len(lines) == 0 {
		return ""
	}
	return lines[0].String()
}

// operator asks latex, which sets operators and relations apart from factors.
func (f *formula) operator(source string) bool {
	drawn := latex.Render("x"+source+" x", latex.Look{Glyphs: f.glyphs})
	return drawn.Err() == nil && len(drawn.Lines()) == 1 && strings.Contains(drawn.Lines()[0].String(), " ")
}

// limits reports the operators with scripts above and below them.
func (f *formula) limits(base string) bool {
	switch row := f.rendered(base); row {
	case "lim", "max", "min", "sup", "inf", "argmax", "argmin":
		return true
	default:
		return text.NextCluster(row, 0) == len(row)
	}
}

// multiplies reports whether what follows would join the last factor.
func (f *formula) multiplies() bool {
	next := *f
	next.skipSpace()
	if next.at == len(next.source) {
		return false
	}
	switch c := next.source[next.at]; c {
	case '\\':
		name := next.macro()
		return name != "" && name != `\quad` && name != `\qquad` && name != `\}` && !next.operator(name)
	case '^', '_', '(', '[', '{':
		return true
	default:
		return c >= 0x80 || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))
	}
}

// terms reports a row with a space or a slash outside its parentheses.
func terms(row string) bool {
	depth := 0
	return strings.ContainsFunc(row, func(r rune) bool {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		return depth == 0 && (r == ' ' || r == '/')
	})
}

// factor reports a row that needs no parentheses beside a sign: a number, a
// word, or one letter with its scripts.
func factor(row string) bool {
	if strings.IndexFunc(row, func(r rune) bool { return !unicode.IsDigit(r) && r != '.' }) < 0 {
		return true
	}
	letters := 0
	for i, r := range row {
		switch {
		case i == 0 && len(row) > 1 && strings.ContainsRune("d∂Δδ", r):
		case unicode.Is(unicode.Lm, r), unicode.Is(unicode.No, r), unicode.Is(unicode.M, r), strings.ContainsRune("⁺⁻⁼⁽⁾₊₋₌₍₎′'", r):
		case unicode.IsLetter(r):
			letters++
		default:
			return false
		}
	}
	return letters == 1 || len(row) > 2 && strings.IndexFunc(row, func(r rune) bool { return !unicode.IsLetter(r) || r >= 0x80 }) < 0
}

func escaped(row string) string {
	return strings.NewReplacer(`\`, `\\`, "{", `\{`, "}", `\}`, "%", `\%`, "$", `\$`, "#", `\#`, "_", `\_`).Replace(row)
}
