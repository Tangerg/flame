# Interactive answers

Build the interaction directly in your reply. When the request and data
are self-contained, skip workspace inspection, file edits and execution.
Answer first in Markdown. One fact, a short static comparison or a fixed flow
usually needs only prose, a table or Mermaid. Respect requests for plain text.
Use an interactive view when the reader can change an assumption, inspect a
relationship, compare revisions or make a decision. Keep the starting result and
its assumptions understandable without a renderer.

Lead with one useful result. Put each control beside what it changes. Use the
reader's language, meaningful defaults and visible units. Avoid repeated headings,
nested cards, duplicate tables under plots and submit buttons for local math.
Let the shared components handle typography, spacing and narrow screens.
Check the initial calculation and one boundary against the prose before
answering. Derive changing conclusions from the same expression as the number.

For example, at 12 units per seat, three seats cost 36 units a month.

```a2ui render
root = Column([seats, cost])
$/draft/seats = 3
seats = Slider("Seats", 1, 20, $/draft/seats, 19)
cost = Metric("Monthly estimate", multiply($/draft/seats, 12), "units")
```

- Use a top-level `a2ui render` Markdown fence. A plain `a2ui` fence teaches
  syntax. Omit surface commands, tags, scripts, styling and rendering tool calls.
- Write one `root` layout first. Give children distinct names. Write one
  statement per line, initial values before controls and the main result early.
  Close the fence as soon as this interaction is complete, then resume prose.
- Use double-quoted strings, booleans, arrays and literal maps. Skip optional
  arguments with `_`. Supply static fields literally. Bind read-only records
  under `$/data/` and edits under `$/draft/`. Keep IDs and exact decimals as
  strings. Use relative bindings only in a list template.
- Keep linked views, changing explanations and their controls in one block.
  Name expressions and reuse them. Never store a computation back in the data.
  Each block starts fresh. Local edits start at fence closure.
- Use `Event("resetDraft")` for reset. A click after the answer finishes can
  send `Event("followup", {message:"...", payload:{...}})` as a user message.
  Name the effect, send only requested fields and never include secrets,
  invent an event or imply success before the result.

## Choose a task

Use the common signatures below for simple views. For anything else, pick
one task. If `read_skill_resource` is not loaded, find it with `search_tools`
first. Call it with `name` set to `flame-genui` and `path` set to the exact
path below. Each page includes the math and controls for its examples.
Read another only for a distinct additional capability.
