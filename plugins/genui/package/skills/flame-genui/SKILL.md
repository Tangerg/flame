---
name: "flame-genui"
description: "Use A2UI Express for interactive forms, adjustable estimates, editable lists, plots, diagrams, revisions and image comparisons in an answer."
---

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
• Card(child (static), weight? (static), visible?)
  - child: The ID of the single child component to be rendered inside the card. To display multiple elements, you MUST wrap them in a layout component (like Column or Row) and pass that container's ID here. Do NOT pass multiple IDs or a non-existent ID.
• CheckBox(label, value, weight? (static), disabled?, visible?, checks? (static))
  - label: The text to display next to the checkbox.
  - value: The current state of the checkbox (true for checked, false for unchecked).
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• Column(children, justify? (static), align? (static), weight? (static), visible?)
  - children: Defines the children. Use an array of strings for a fixed set of children, or a template object to generate children from a data list. Children cannot be defined inline, they must be referred to by ID.
  - justify: Defines the arrangement of children along the main axis (vertically). Use 'spaceBetween' to push items to the edges (e.g. header at top, footer at bottom), or 'start'/'end'/'center' to pack them together. Must be one of: 'start', 'center', 'end', 'spaceBetween', 'spaceAround', 'spaceEvenly', 'stretch'
  - align: Defines the alignment of children along the cross axis (horizontally). This is similar to the CSS 'align-items' property. Must be one of: 'center', 'end', 'start', 'stretch'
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
• TextField(label, value, placeholder?, variant? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The text label for the input field.
  - value: The value of the text field.
  - placeholder: The placeholder text for the input field.
  - variant: Number inputs edit strings. Never request secrets. Must be one of: 'longText', 'number', 'shortText'
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• areComponentsValid(componentIds)
  - Description: Check the named inputs in the current data scope, including unfinished edits. Use their IDs as strings.
• formatNumber(value, decimals?, grouping?)
  - Description: Formats a number with the specified grouping and decimal precision.
  - value: The number to format.
  - decimals: Optional. The number of decimal places to show. Defaults to 0 or 2 depending on locale.
  - grouping: Optional. If true, uses locale-specific grouping separators (e.g. '1,000'). If false, returns raw digits (e.g. '1000'). Defaults to true.
• formatString(value)
  - Description: Interpolate paths such as ${/draft/name} in a string.
• length(value, min?, max?)
  - Description: Checks string length constraints.
  - min: The minimum allowed length.
  - max: The maximum allowed length.
• numeric(value, min?, max?)
  - Description: Checks numeric range constraints.
  - min: The minimum allowed value.
  - max: The maximum allowed value.
• required(value)
  - Description: Checks that the value is not null, undefined, or empty.
  - value: The value to check.
