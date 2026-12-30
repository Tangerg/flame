---
name: "flame-genui"
description: "Load first for interactive answers in this chat. Build forms, checklists, adjustable calculations, diagrams, playback, data explorers or reviews with A2UI Express. Use Markdown for fixed answers or to ask for missing facts. For supplied data go straight to this Skill. Skip workspace inspection, shell and scripts."
---

# Interactive replies

Use the reader's language. Choose Markdown for a fixed answer, Mermaid
for a fixed flow. If a factual answer lacks essential inputs, ask for
them in plain text unless the reader requested a form or exploration.
Preserve the range, initial value, exact digits and signs.
Keep supplied units. Never invent a unit or currency. For plain counts,
name the measure in the label and omit the unit argument.

Start with the view. State fixed assumptions once if needed.
Bind every changing conclusion. Avoid repeating it in Markdown.
Omit usage instructions.

Lead with one editable value and its correct result. Include every price
rule before showing a total. Declare anything above the control first.
Add details below it so the control stays in place. Close when complete.

Avoid extra fields, repeated titles and nested cards. The theme handles
color, typography and motion. No HTML, CSS, SVG or scripts.

For supplied data use only this Skill and its needed pages. Search
the given rows locally. Skip external lookups, workspace inspection,
shell and scripts. Basic controls, estimates, steps, searchable charts
and simple chat forms need only this core.
Only for additional features read the matching page once with
`read_skill_resource`, `name="flame-genui"` and its listed path.

Use a top-level `a2ui render` fence. Plain `a2ui` shows source.
Start with a component call on the right of `root =`. Never assign
a bare name. One statement per line. List children in display order.
Define the first control and its live result before secondary details.

```a2ui render
root = Column([lessons, durationView])
$/draft/n = 2
lessons = NumberField("Lessons",$/draft/n,0,10)
durationValue = multiply($/draft/n,45)
durationView = Metric("Class time",durationValue,"min")
```

- Calculations and components share one namespace. Use distinct names
  like `totalValue` and `totalView`. Define each name once. Only components
  go in child lists. Reach every component from root.
  For one named view use `root = Column([view])` then
  define `view`. Linked results share a fence. Finish every child in it.
  Never close a partial view and start over. Each fence has its own root.
- For `bind value` pass a writable path like `$/draft/n`, initialized
  separately. Fixed data goes in `$/data/key`. Separate segments with /.
  Keep calculations in named expressions or inside results, never in paths.
  Double-quote strings and IDs. Leave numbers including 0.1 unquoted.
- Positional arguments precede named options like `variant="caption"`.
  Only object fields take a colon. Put commas between checks too.
  `?` starts a check on a field or button. Never write `?checks`.
- NumberField edits whole counts. Slider includes exact entry.
  Steps count divisions. With steps add playback="steps" for a walkthrough
  or playback="motion" for smooth changes.
- Use Metric for one value, `Facts([{label:"Total",value:totalValue,unit:"kg"}])`
  for several, `Sentence(["Total ",totalValue," kg."])` for mixed parts.
  `select(compare(cost,budget,"gt"),"Over","Within")` updates a verdict.
  formatString takes literal templates with paths like "Day ${/draft/day}".

Flow reveals only the selected step's detail. Bind its one-based step,
then supply the detail texts. For a separate conditional view use
`Text("Ready",visible=equals($/draft/step,2))`.

```a2ui render
root = Flow("Route",[{label:"Pack",detail:$/data/pack},{label:"Ship",detail:$/data/ship}],$/draft/step,connector="line")
$/draft/step = 1
$/data/pack = "Protect the item. Use padding."
$/data/ship = "Hand it to the carrier. Keep the receipt."
```

For repeated data write each row once. Give equal-width rows unique
simple field names with records. Use null for missing values. Search
only the requested fields. Share the matches. With `tableLabel` the
chart already shows a sortable, copyable table. Omit it to collapse.

```a2ui render
root = Column([find, totalView, chart])
$/draft/q = ""
find = Search("Find a branch",$/draft/q)
$/data/items = [["Main",9],["Hill",4],["River",0]]
rows = search(records($/data/items,["name","loans"]),$/draft/q,["name"])
totalView = Metric("Loans",aggregate(rows,"sum","loans"))
chart = Plot("Loans by branch","name",[{kind:"bar",field:"loans",label:"Loans"}],rows,xLabel="Branch",tableLabel="Details")
```

Use `sum` to total a field, even when each row holds a count.
Use the value's unit for a total. The grouping key only names rows.
Use `count` for how many rows match or how many flags are true.
Use `observed` for usable measures including zero. A sum without
measures is unavailable. For standalone tables or grouping read
explore. For a curve or selectable plot read plot.

Always name `action=` on Button. The second slot is the variant.
Keep inspection and local edits in this message. To reset use
`Button(Text("Reset"),action=resetDraft())`. Never collect secrets or
invent events. For installed services read actions and use genui_operations.

When the reader asks to pass data to the next chat turn, include a
`followup` button for review. Clicking it previews the exact message
and requested fields without sending. Only a separate confirmation
sends them. No tools are needed. Give `?areComponentsValid` control IDs.

```a2ui render
root = Column([note, submit])
$/draft/note = ""
note = TextField("Note",$/draft/note,?required($/draft/note,"Add a note."))
submit = Button(Text("Review note"),action=Event("followup",{note:$/draft/note},userMessage="Discuss my note"),?areComponentsValid(["note"],"Check the note."))
```

## Choose by the main interaction

- Calendar dates, compound growth and nonlinear estimates → `references/estimate.md`
- Compare alternatives, savings and decisions including cost curves → `references/compare.md`
- Standalone tables, selected rows, groups, filters and rankings → `references/explore.md`
- Curves, trends or waves including live values and sortable sample tables → `references/plot.md`
- Drawings, drag handles, rotating parts, tracks and dials → `references/explain.md`
- Recorded images or code revisions → `references/review.md`
- Forms with choices, dates or extra checks (email, length, regex) → `references/collect.md`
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
Switch(label,value,weight?*,disabled?,visible?) bind value ?checks
Search(label,value,placeholder?,weight?*,disabled?,visible?) bind value ?checks
Text(text,variant?*,weight?*,visible?) variant="caption"|"body"
Row(children,justify?*,align?*,weight?*,gap?*,visible?) justify="center"|"end"|"spaceAround"|"spaceBetween"|"spaceEvenly"|"start"|"stretch" align="start"|"center"|"end"|"stretch" gap="none"|"tight"|"normal"|"loose"
Column(children,justify?*,align?*,weight?*,gap?*,visible?) justify="start"|"center"|"end"|"spaceBetween"|"spaceAround"|"spaceEvenly"|"stretch" align="center"|"end"|"start"|"stretch" gap="none"|"tight"|"normal"|"loose"
Button(child,variant?*,action,weight?*,disabled?,visible?) variant="default"|"primary"|"borderless" children=Text|Icon ?checks
Tabs(tabs,weight?*,visible?)
Plot(label,xField*,series*,rows,axis?*,selection?*,threshold?,band?*,xLabel?,tableLabel?,referenceX?*,visible?) axis="category"|"number"|"time"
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
areComponentsValid(componentIds)
records(items,fields)
search(items,query,fields?)
aggregate(items,op,field?,weightField?) op="count"|"observed"|"sum"|"avg"|"min"|"max"
resetDraft() action
