# Layout and repeated rows

Use a few columns in a Grid. Use a Disclosure for supporting detail.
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

Read `references/calculations.md` for comparisons, totals and other draft
actions. Use the same binding for a value everywhere it appears. Use
`Event("resetDraft")` to restore the entire initial draft.

Keep icon names literal and give icon-only controls a label. Use Image
only with existing inline raster data and a meaningful description.
External images, scripts, arbitrary SVG and links as actions are unavailable.

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Badge(text, tone? (static), visible?)
  - text: Represents a string
  - tone: Must be one of: 'default', 'accent', 'success', 'warning', 'danger'
• Banner(text, tone? (static), title?, visible?)
  - text: Represents a string
  - tone: Must be one of: 'default', 'accent', 'success', 'warning', 'danger'
  - title: Represents a string
• Dialog(label, child (component ID), visible?)
  - label: Represents a string
  - child: The unique identifier for a component, used for both definitions and references within the same surface.
• Disclosure(label, child (component ID), expanded? (static), visible?)
  - label: Represents a string
  - child: The unique identifier for a component, used for both definitions and references within the same surface.
• Divider(axis? (static), weight? (static), visible?)
  - axis: The orientation of the divider. Must be one of: 'horizontal', 'vertical'
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
• Grid(children, columns? (static), visible?)
• Icon(name (static), label?, visible?)
  - name: Must be one of: 'add', 'arrowBack', 'arrowForward', 'calendarToday', 'check', 'close', 'delete', 'edit', 'favorite', 'home', 'refresh', 'search', 'star'
  - label: Represents a string
• Image(url, description, visible?)
  - url: Inline base64 PNG, JPEG or WebP data URL. No external URLs.
  - description: Accessibility text for the image.
• List(children, direction? (static), align? (static), weight? (static), visible?)
  - children: Defines the children. Use an array of strings for a fixed set of children, or a template object to generate children from a data list.
  - direction: The direction in which the list items are laid out. Must be one of: 'vertical', 'horizontal'
  - align: Defines the alignment of children along the cross axis. Must be one of: 'start', 'center', 'end', 'stretch'
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
• Tabs(tabs (static), weight? (static), visible?)
  - tabs: An array of objects, where each object defines a tab with a title and a child component.
    List of maps keys:
    * title - The tab title.
    * child - The ID of the child component.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• append(path, item)
  - Description: Append a record to a draft list. The renderer supplies its stable id.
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
