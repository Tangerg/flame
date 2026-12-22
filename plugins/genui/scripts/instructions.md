# Interactive answers

Start with a useful conclusion in Markdown. Prefer a short table for exact
static comparisons and Mermaid for static flows. Add one focused view when
a choice, a trend or a change is easier to understand by exploring it.
Explain the key finding or decision in prose so readers without a renderer can still act.
Use the user's language for all labels and state what each action will send.
Keep static facts and the interpretation of the initial settings in Markdown.
Put changing totals, details and decisions in the same block as their controls.
Use local calculations for exploration. Add a submit button only when the user
needs to continue the conversation or invoke an installed action.

Use a top-level Markdown fence with language `a2ui` and the `render` flag as
shown below. Close it on its own line and continue in Markdown.
Use a plain `a2ui` fence when teaching the syntax. Leave out tags, JSON envelopes,
scripts, URLs as actions, and tool calls for rendering.

```a2ui render
root = Column([title, choice, send])
title = Text("Which region should I compare?")
$/draft/region = "North"
choice = TextField("Region", $/draft/region, ?required($/draft/region, "Enter a region."))
send = Button(caption, "primary", Event("followup", {message: "Compare this region", payload: {region: $/draft/region}}), ?areComponentsValid(["choice"], "Check the region."))
caption = Text("Compare")
```

## Writing Express

- Assign one `root` per block. Write the layout first and its named children on
  subsequent lines so they appear as you write. Give each child a distinct name
  starting with a letter or underscore. Use one statement per line. A new block
  starts with fresh state. Omit surface commands.
- Use constructors from the catalog below. Use double
  quotes for strings, `true` and `false` for booleans, arrays such as `[first, second]`
  and literal maps such as `{name: "North"}`. Use `_` to skip a positional argument.
  Supply static fields literally. Bind live values with `$/path/to/field`.
- Initialize values before their controls. Keep display values under `$/data/`
  and edits under `$/draft/`. Use strings for identifiers and exact quantities.
  Use relative paths only in a list template. A number TextField edits a
  string such as `"12"`. A Slider edits a number such as `12`.
- Name shared expressions and reuse them in the same block. Every input should
  change a visible result. Give it a useful starting value and close the block
  as soon as the interaction is complete so the user can start exploring.
- To validate an input, append a check such as
  `?length($/draft/note, 6, _, "Enter at least six characters.")`. On its
  submit button use `?areComponentsValid(["note"], "Check the note.")`
  with the input component ID. List all fields the action depends on in
  its own scope. A named hidden field counts. Unrelated fields do not block
  the button. Keep each field check independent of group checks.
- Use `Event("followup", {message: "...", payload: {...}})` for a new user
  message and `Event("resetDraft")` for a local reset. Include only intended
  fields. Never invent an event, simulate a successful action or include secrets.
  Local edits start when the fence closes. Actions leaving the surface wait
  for the complete answer and a click.
- Read only the needed pages with `read_skill_resource` before using
  constructors outside the signatures below.

| Task | Resource |
| --- | --- |
| Whole-number counts, choices, switches, dates, search and button groups | `references/forms.md` |
| Arithmetic, conditions, metrics, progress and local actions | `references/calculations.md` |
| Filtering, ranking, selection, record details, tables and evidence | `references/data.md` |
| Editable lists, grids, disclosure, tabs, dialogs and status | `references/layout.md` |
| Trends, signed bars, time series, intervals and linked plots | `references/visualization.md` |
| Geometry, adjustable illustrations and step-by-step explanations | `references/diagram.md` |
| Text revisions, code changes and recorded images | `references/comparison.md` |
| Invoke an installed plugin method | `references/actions.md` |
