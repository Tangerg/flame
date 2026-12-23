# Edit a checklist or line items
A list template creates one instance per item. Relative bindings edit only
their own row. Read-only lists under `$/data` cannot host relative edits.

To add, delete or move records, initialize an array directly under `$/draft`.
Each initial record needs a unique nonempty string `id`. Keep it immutable.
Pass a quoted absolute list path and use the template's `$id` to identify
an item. Omit `id` when appending. The renderer supplies it at click time.
Use `@index()` only for the current position. Edit fields with relative
bindings inside the source list. Projected tables and charts are read-only.

```a2ui render
root = Column([tasks, addTask, completed])
$/draft/tasks = [{id:"read",label:"Read",done:true}, {id:"approve",label:"Approve",done:false}]
tasks = List(_template($/draft/tasks, task))
task = Column([name, done, buttons])
name = TextField("Task", $label)
done = CheckBox("Complete", $done)
buttons = Row([up, drop])
up = Button(upLabel, "borderless", move("/draft/tasks", $id, "up"), _, equals(@index(), 0))
upLabel = Text("Move up")
drop = Button(dropLabel, "borderless", remove("/draft/tasks", $id))
dropLabel = Text("Delete")
addTask = Button(addLabel, _, append("/draft/tasks", {label:"New task",done:false}))
addLabel = Text("Add task")
completed = Metric("Completed", aggregate($/draft/tasks, "count", "done"))
```

Use `aggregate($/draft/items,"sum","price","quantity")` for a weighted total.
Use `Event("resetDraft")` to restore the entire initial draft.

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• CheckBox(label, value, weight? (static), disabled?, visible?, checks? (static))
  - label: The text to display next to the checkbox.
  - value: The current state of the checkbox (true for checked, false for unchecked).
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• Grid(children, columns? (static), visible?)
• List(children, direction? (static), align? (static), weight? (static), visible?)
  - children: Defines the children. Use an array of strings for a fixed set of children, or a template object to generate children from a data list.
  - direction: The direction in which the list items are laid out. Must be one of: 'vertical', 'horizontal'
  - align: Defines the alignment of children along the cross axis. Must be one of: 'start', 'center', 'end', 'stretch'
• NumberField(label, value, min (static), max (static), weight? (static), disabled?, visible?, checks? (static))
  - label: Represents a string
  - value: A bounded whole-number count below /draft.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• ProgressIndicator(label, value, max? (static), visible?)
  - label: Represents a string
  - value: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
• TextField(label, value, placeholder?, variant? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The text label for the input field.
  - value: The value of the text field.
  - placeholder: The placeholder text for the input field.
  - variant: Number inputs edit strings. Never request secrets. Must be one of: 'longText', 'number', 'shortText'
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• aggregate(items, op, field?, weightField?)
  - Description: Reduce items by row-relative field. Count truthy fields or multiply numeric values by weightField. Booleans count as 1 or 0.
  - items: A value that can be a literal, a path, or a function call returning any type.
• append(path, item)
  - Description: Append a record to a draft list. The renderer supplies its stable id.
• formatString(value)
  - Description: Interpolate paths such as ${/draft/name} in a string.
• move(path, id, direction)
  - Description: Move a draft item one position by id.
  - id: Represents a string
• pluralize(value, zero?, one?, two?, few?, many?, other)
  - Description: Returns a localized string based on the Common Locale Data Repository (CLDR) plural category of the count (zero, one, two, few, many, other). Requires an 'other' fallback. For English, just use 'one' and 'other'.
  - value: The numeric value used to determine the plural category.
  - zero: String for the 'zero' category (e.g., 0 items).
  - one: String for the 'one' category (e.g., 1 item).
  - two: String for the 'two' category (used in Arabic, Welsh, etc.).
  - few: String for the 'few' category (e.g., small groups in Slavic languages).
  - many: String for the 'many' category (e.g., large groups in various languages).
  - other: The default/fallback string (used for general plural cases).
• remove(path, id)
  - Description: Remove the draft item with the given id.
  - id: Represents a string
