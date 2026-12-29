---
name: "flame-genui"
description: "Load first for interactive answers in this chat. Build forms, checklists, adjustable calculations, diagrams, playback, data explorers or reviews with A2UI Express. For supplied data go straight to this Skill. Skip workspace inspection, shell and scripts. Use Markdown for fixed answers."
---

# Interactive replies

Use the reader's language. Choose Markdown for a fixed answer, Mermaid
for a fixed flow. For exploration preserve the range, initial value, exact
digits, signs and units. Never invent a currency.

Start with the view. State fixed assumptions once if needed.
Keep changing conclusions in bound results. Omit usage instructions.

Lead with one editable value and its correct result. Include every price
rule before showing a total. Declare anything above the control first.
Add details below it so the control stays in place. Close when complete.

Avoid extra fields, repeated titles and nested cards. The theme handles
color, typography and motion. No HTML, CSS, SVG or scripts.

Use a top-level `a2ui render` fence. Use plain `a2ui` for source.
For supplied data write the answer directly. Skip shell, scripts, files,
search and calculation tools. For simple controls, math and selectable
steps the core below suffices. For other tasks read the one matching
page with `read_skill_resource` using `name="flame-genui"` and its listed
path. Each page includes its supporting views. Reuse what you have read.

Write one statement per line. Start with a component call on the right
of `root =`. Never assign a bare name. For one named view write
`root = Column([table])` then define `table`. List children in display
order. Initialize one field, write its control and the shortest correct
result, then fill in other children. For example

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
  such as `?required($/draft/n,"Enter a count.")`. A leading `?` marks
  a validation rule. Use it only on its field or button. Do not type `?checks`.
- NumberField edits whole counts. Slider includes exact entry. Label units.
  Use real bounds. Steps count divisions. With steps add playback="steps"
  for a walkthrough or playback="motion" for smooth changes.
- Metric for one value, Facts([{label:"Total",value:total,unit:"kg"}]) for
  several. Sentence(["Total ",total," kg."]) mixes text and numbers.
  Use select(compare(cost,budget,"gt"),"Over","Within") for decisions.
  formatString takes only literal templates with paths like "Day ${/draft/day}".
- For revisions use Diff("Edit","Old.","New.") directly.
- Local edits need no submit. Never request secrets or invent events.
  For a chat submission read collect. For an installed service action
  read actions and use genui_operations.

Bind Flow's one-based step. Give each choice a brief inline explanation.
For extra tips, append one conditional Text per step. For longer details
use paths like `detail:$/data/pack` and supply the text after the control.

```a2ui render
root = Column([path, pack, send])
$/draft/step = 1
path = Flow("Route",[{label:"Pack",detail:"Protect the item."},{label:"Ship",detail:"Hand it to the carrier."}],$/draft/step,connector="line")
pack = Text("Use padding.",visible=equals($/draft/step,1))
send = Text("Keep the receipt.",visible=equals($/draft/step,2))
```

## Choose by the main interaction

- Calendar dates, compound growth and nonlinear estimates → `references/estimate.md`
- Compare alternatives, savings and decisions including cost curves → `references/compare.md`
- Search or group supplied rows with totals, sortable tables and charts → `references/explore.md`
- Curves, trends or waves including live values and sortable sample tables → `references/plot.md`
- Drawings, drag handles, rotating parts, tracks and dials → `references/explain.md`
- Recorded images or code revisions → `references/review.md`
- Quotes and forms including prices, choices, checks, reset and chat submission → `references/collect.md`
- Editable rows, totals, checklists, progress, removal and reordering → `references/checklist.md`
- Query an installed plugin, use results or confirm a command → `references/actions.md`

## Express arguments

Keyword arguments (`param=value`) and positional arguments with `_` placeholders are supported. Use `_` (or keyword arguments on component/function calls) to skip optional positional arguments; never pass `null` as a placeholder.
Variable names MUST start with a letter or underscore, and only contain letters, digits, and underscores.
- Strings: Quoted with `"` or `"""`. Support for `\n`, `\t`, `\\`, and `\"` escapes.

## Common signatures

An argument ending in `?` is optional. `*` marks literal structure. Omit argument markers. Keep the leading `?` on check rules.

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
?required(value,message?)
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
resetDraft() action
