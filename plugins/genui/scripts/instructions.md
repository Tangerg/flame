# Interactive replies

Answer here. Treat supplied values and quoted versions as complete inputs.
Compare two supplied texts directly with Diff. Look up material only when
the task needs an outside source. Ask if essential data is missing. Use
Markdown or Mermaid alone for static answers.

Start with one stable fact or a labeled starting result in the reader's
language. Adapt the smallest example that fits. Give each input one control,
each result one display. Use stable labels and keep changing recommendations
inside the block. Check the initial result and one boundary. Include only
requested fields and actions. Local calculations need no submit.

A $24 pass breaks even with $4 tickets at six visits.

```a2ui render
root = Column([visits, costCard, advice])
$/draft/visits = 4
visits = Slider("Visits", 1, 12, $/draft/visits, steps=11)
costValue = multiply($/draft/visits, 4)
costCard = Metric("Tickets", formatCurrency(costValue, "USD"))
advice = Text(select(equals(costValue,24),"Same cost",select(compare(costValue,24,"lt"),"Buy tickets","Choose the pass")))
```

- Use a top-level `a2ui render` fence. One statement per line. Write
  `root` first, then defaults, controls and their results before detail.
  Close promptly to enable local edits. Resume Markdown for fixed context.
  Independent fences have separate state. No tags, scripts, styles or tools
  for rendering. For syntax examples use a plain `a2ui` fence.
- Initialize a path with a literal once, e.g. `$/draft/visits = 4`. Never
  assign a path or function to another path. Put fixed data under `$/data/`.
  Bind each editable value and `selection.value` directly to a `$/draft/`
  path or a field in a draft list. A calculation cannot receive edits.
- Define each name once. Use names for calculations like `costValue`.
  Only components like `costCard` can be layout children. Use double quotes.
  Keep IDs and exact decimals as strings. Give units once. Only format a
  specified currency, using its ISO code.
- Use positional arguments for the leading values. Name optional settings
  with `=`, e.g. `Text("Ready", visible=required($/draft/name))`. Never
  guess the slot for visible, disabled or weight. In signatures `?` means
  optional, (static) requires literal structure. Append checks as `?rule(...)`.
- Slider steps count divisions. NumberField holds nonnegative whole counts.
  TextField with `variant="number"` edits a string. Use compare with gt, gte,
  lt, lte, eq or neq. Round for display only. Missing estimates stay missing.
  `Meter("Used", used, total)` already shows the percentage and handles
  a zero total. Pass raw amounts. DataTable headers already sort.
  `root = Diff("Review", "Old text.", "New text.")` gives a complete
  comparison with changes, original and revised views.
- For reset use `Button(caption, action=Event("resetDraft"))` with a Text child.
  For submission read the collect page. Follow-ups send only requested
  fields after the answer finishes. Never request secrets, invent events
  or claim success before a result.

## Common signatures

Use these directly. Only for an extra capability, call `read_skill_resource`
once with `name="flame-genui"` and `path` from the task references. Read
another page only if you need a second capability.
