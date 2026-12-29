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
