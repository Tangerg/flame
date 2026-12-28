---
name: "flame-genui"
description: "Load first for an interactive answer in A2UI Express. Let readers change inputs and see results, filter tables, check items, adjust diagrams, play steps, compare revisions or review a submission. Use Markdown for fixed answers. Local views need no shell, search or other tools."
---

# Interactive replies

Use the reader's language. Choose Markdown for a fixed answer, Mermaid
for a fixed flow. For exploration preserve the range, initial value, exact
digits, signs and units. Never invent a currency.

Start with the view or one fixed fact. A changing number, comparison
or recommendation belongs only in a bound result. Never restate it in
Markdown. Show each result once. Omit usage instructions.

Let the reader change one value and see the correct answer immediately.
Write that pair before extra fields, explanations, drawings and actions.
Keep the control and result in place as the rest arrives. A total needs
all its inputs. If a discount comes later, label the earlier amount
as a subtotal or wait. Close as soon as the view is complete.

Avoid extra fields, repeated titles and nested cards. The theme handles
color, typography and motion. No HTML, CSS, SVG or scripts.

Start a top-level `a2ui render` fence. For source alone use plain `a2ui`.
For supplied data answer directly. No script, shell, file, search or
calculation tools. Start writing when the signatures below suffice.
For more, pick the one page matching the main interaction. Read it with
`read_skill_resource` using `name="flame-genui"` and the listed path.

Write one statement per line. First assign a component call to `root`.
For a single control use it as root. Otherwise list child names in
display order. Initialize one field, write its control and the shortest
correct result, then fill in other children. For example

```a2ui render
root = Column([lessons, duration])
$/draft/n = 2
lessons = NumberField("Lessons",$/draft/n,0,10)
duration = Metric("Class time",multiply($/draft/n,45),"min")
```

- Define each name once. Reach every component from root. Only components
  go in child lists. Always name the button action, as in
  `Button(Text("Reset"),action=resetDraft())`. The second slot is the variant.
  Use named controls for checks and keep large views out of the root line.
  Linked results share a fence. Independent fences start fresh with their own root.
- Where marked `bind value`, pass an editable path like `$/draft/n`, never
  a literal or calculation. Initialize it separately. Fixed data goes in
  `$/data/key`. Use / between segments. Do not replace parent
  objects. Put single-use math directly in a result. Use double quotes
  for strings and exact IDs. Keep numbers unquoted, including 0.1.
- Positional first, then named options like `Text("Tip",variant="caption")`.
  Only object fields use a colon. Where marked `?checks`, append rules
  such as `?required($/draft/n,"Enter a count.")`. Do not type `?checks`.
- NumberField edits whole counts. Slider includes exact entry. Label units.
  Use real bounds. Steps count divisions. With steps add playback="steps"
  for a walkthrough or playback="motion" for smooth changes.
- Metric for one value, Facts([{label:"Total",value:total,unit:"kg"}]) for
  several. Sentence(["Total ",total," kg."]) mixes text and numbers.
  Use select(compare(cost,budget,"gt"),"Over","Within") for decisions.
  formatString takes only literal templates with paths like "Day ${/draft/day}".
- For revisions use Diff("Edit","Old.","New.") directly.
- Local edits need no submit. Never request secrets or invent events.
  For a form with prices, checks or submission, collect covers the whole
  form. For installed actions read actions and use genui_operations.

For a selectable path, bind Flow's one-based step before writing details.

```a2ui render
root = Flow("Route",[{label:"Pack",detail:$/data/pack},{label:"Ship",detail:$/data/ship}],$/draft/step,connector="line")
$/draft/step = 1
$/data/pack = "Wrap the item."
$/data/ship = "Hand it to the carrier."
```

## Express arguments

Keyword arguments (`param=value`) and positional arguments with `_` placeholders are supported. Use `_` (or keyword arguments on component/function calls) to skip optional positional arguments; never pass `null` as a placeholder.
Variable names MUST start with a letter or underscore, and only contain letters, digits, and underscores.
- Strings: Quoted with `"` or `"""`. Support for `\n`, `\t`, `\\`, and `\"` escapes.

## Common signatures

`?` optional, `*` literal structure. Omit markers in calls.

Flow(label,steps*,value,connector?*,playback?*,weight?*,disabled?,visible?) connector="arrow"|"line" playback="steps" bind value ?checks
NumberField(label,value,min*,max*,weight?*,disabled?,visible?) bind value ?checks
TextField(label,value,placeholder?,variant?*,weight?*,disabled?,visible?) variant="longText"|"number"|"shortText" bind value ?checks
CheckBox(label,value,weight?*,disabled?,visible?) bind value ?checks
Slider(label?,min?*,max*,value,steps?*,weight?*,playback?*,diagram?,handle?*,disabled?,visible?) playback="steps"|"motion" children=Diagram bind value ?checks
Text(text,variant?*,weight?*,visible?) variant="caption"|"body"
Row(children,justify?*,align?*,weight?*,gap?*,visible?) justify="center"|"end"|"spaceAround"|"spaceBetween"|"spaceEvenly"|"start"|"stretch" align="start"|"center"|"end"|"stretch" gap="none"|"tight"|"normal"|"loose"
Column(children,justify?*,align?*,weight?*,gap?*,visible?) justify="start"|"center"|"end"|"spaceBetween"|"spaceAround"|"spaceEvenly"|"stretch" align="center"|"end"|"start"|"stretch" gap="none"|"tight"|"normal"|"loose"
Button(child,variant?*,action,weight?*,disabled?,visible?) variant="default"|"primary"|"borderless" children=Text|Icon ?checks
Tabs(tabs,weight?*,visible?)
Diff(label,original,revised,language?*,visible?)
Sentence(parts*,visible?)
Facts(entries*,layout?*,visible?) layout="columns"|"rows"
Grid(children,columns?*,gap?*,visible?) gap="none"|"tight"|"normal"|"loose"
Metric(label,value,unit?,baseline?*,visible?)
Meter(label,value,max,visible?)
ProgressIndicator(label,value,max?,visible?)
required(value)
formatString(value)
formatNumber(value,decimals?,grouping?)
formatCurrency(value,currency,decimals?,grouping?)
add(a,b)
subtract(a,b)
multiply(a,b)
divide(a,b)
min(a,b)
max(a,b)
mod(a,b)
abs(value)
floor(value)
ceil(value)
lerp(a,b,t)
round(value,decimals?)
clamp(value,min?,max?)
compare(a,b,op) op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"
equals(a,b)
select(condition,then,else)
resetDraft()

## Task references

- Calendar dates, compound growth and nonlinear estimates → `references/estimate.md`
- Compare alternatives, rank savings or plot costs → `references/compare.md`
- Search, group, filter or sort records with tables and charts → `references/explore.md`
- Sampled curves, trends, intervals and waves with linked tables → `references/plot.md`
- Custom geometry, drag handles, angles and motion tracks → `references/explain.md`
- Recorded images or code revisions → `references/review.md`
- Forms, quotes, choices, validation and submission → `references/collect.md`
- Editable lists, checklists with progress and reordering → `references/checklist.md`
- Query an installed plugin, use results or confirm a command → `references/actions.md`
