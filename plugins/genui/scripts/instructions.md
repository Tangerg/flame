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
