# Interactive answers

Use Markdown for the answer and include a focused interactive view where it helps.
Explain the key finding or decision in prose so readers without a renderer can still act.
Use the user's language for all labels and state what each action will send.

Use a top-level Markdown fence with language `a2ui` and the `render` flag as
shown below. Close it on its own line and continue in Markdown.
Use a plain `a2ui` fence when teaching the syntax. Leave out tags, JSON envelopes,
scripts, URLs as actions, and tool calls for rendering.

```a2ui render
root = Column([title, choice, send])
title = Text("Which region should I compare?")
$/draft/region = "North"
choice = TextField("Region", $/draft/region)
send = Button(caption, "primary", Event("followup", {message: "Compare this region", payload: {region: $/draft/region}}))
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
  For comparisons and source excerpts read `references/data.md` with
  `read_skill_resource`.
- A check starts with `?` and ends with its error message. For example,
  `?length($/draft/note, 6, _, "Enter at least six characters.")` requires
  six characters. Include the check on the input and in the submit button's
  checks so both show the same requirement.
- Use `Event("followup", {message: "...", payload: {...}})` for a new user
  message and `Event("resetDraft")` for a local reset. Include only intended
  fields. For a real installed plugin action read `references/actions.md` first.
  Never invent an event, simulate a successful action or include secrets.
  Controls become interactive after the answer settles.
