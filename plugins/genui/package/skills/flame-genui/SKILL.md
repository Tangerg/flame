---
name: "flame-genui"
description: "Use A2UI Express for an interactive answer in chat. Let readers adjust inputs and dates, compare costs, explore records and plots, step through diagrams, review revisions, fill out forms or take actions. No app, script or workspace files needed. Use Markdown for static facts."
---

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

- Adjust an estimate, rate, deadline or budget → `references/estimate.md`
- Compare costs and savings or recalculate a ranking (includes sliders, math and charts) → `references/compare.md`
- Search, filter, group, rank or inspect records and evidence (includes row calculations and totals) → `references/explore.md`
- Plot trends, intervals or a function with adjustable parameters (includes sampling and powers) → `references/plot.md`
- Illustrate a relationship or step through a process → `references/explain.md`
- Review prose, code revisions or recorded images → `references/review.md`
- Collect and validate choices, contacts, dates or other fields → `references/collect.md`
- Edit, reorder and total list items → `references/checklist.md`
- Invoke an installed method with explicit user approval → `references/actions.md`

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Button(child (static), variant? (static), action (static), weight? (static), disabled?, visible?, checks? (static))
  - child: The ID of the child component. Use a 'Text' component for a labeled button. Only use an 'Icon' if the requirements explicitly ask for an icon-only button.
  - variant: A hint for the button style. If omitted, a default button style is used. 'primary' indicates this is the main call-to-action button. 'borderless' means the button has no visual border or background, making its child content appear like a clickable link. Must be one of: 'default', 'primary', 'borderless'
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• Column(children, justify? (static), align? (static), weight? (static), visible?)
  - children: Defines the children. Use an array of strings for a fixed set of children, or a template object to generate children from a data list. Children cannot be defined inline, they must be referred to by ID.
  - justify: Defines the arrangement of children along the main axis (vertically). Use 'spaceBetween' to push items to the edges (e.g. header at top, footer at bottom), or 'start'/'end'/'center' to pack them together. Must be one of: 'start', 'center', 'end', 'spaceBetween', 'spaceAround', 'spaceEvenly', 'stretch'
  - align: Defines the alignment of children along the cross axis (horizontally). This is similar to the CSS 'align-items' property. Must be one of: 'center', 'end', 'start', 'stretch'
• Metric(label, value, unit?, baseline? (static), visible?)
  - label: Represents a string
  - value: A value that can be a literal, a path, or a function call returning any type.
  - unit: Represents a string
  - baseline: Show the signed change from this labeled value in the same unit.
    Map keys:
    * label - Represents a string
    * value
• Row(children, justify? (static), align? (static), weight? (static), visible?)
  - children: Defines the children. Use an array of strings for a fixed set of children, or a template object to generate children from a data list. Children cannot be defined inline, they must be referred to by ID.
  - justify: Defines the arrangement of children along the main axis (horizontally). Use 'spaceBetween' to push items to the edges, or 'start'/'end'/'center' to pack them together. Must be one of: 'center', 'end', 'spaceAround', 'spaceBetween', 'spaceEvenly', 'start', 'stretch'
  - align: Defines the alignment of children along the cross axis (vertically). This is similar to the CSS 'align-items' property, but uses camelCase values (e.g., 'start'). Must be one of: 'start', 'center', 'end', 'stretch'
• Slider(label?, min? (static), max (static), value, steps? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The label for the slider.
  - min: The minimum value of the slider.
  - max: The maximum value of the slider.
  - value: The current value of the slider.
  - steps: The number of discrete divisions in the slider range. If specified, the slider will snap to discrete values.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• Text(text, variant? (static), weight? (static), visible?)
  - text: The text content to display. While simple Markdown formatting is supported (i.e. without HTML, images, or links), utilizing dedicated UI components is generally preferred for a richer and more structured presentation.
  - variant: A hint for the base text style. Must be one of: 'caption', 'body'

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• equals(a, b)
  - a: A value that can be a literal, a path, or a function call returning any type.
  - b: A value that can be a literal, a path, or a function call returning any type.
• multiply(a, b)
  - Description: A numeric estimate or null when unavailable.
• required(value)
  - Description: Checks that the value is not null, undefined, or empty.
  - value: The value to check.
• round(value, decimals?)
• select(condition, then, else)
  - condition: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - then: A value that can be a literal, a path, or a function call returning any type.
  - else: A value that can be a literal, a path, or a function call returning any type.
