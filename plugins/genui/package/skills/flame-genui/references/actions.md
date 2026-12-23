# Installed plugin actions

Use these steps only for a button that should invoke a real method.
For a form that continues the conversation use `followup`.

1. Find `genui_operations` with `search_tools`. List methods with a short
   `query` from the plugin name, contribution or method. It matches a
   case-insensitive substring. Omit it to browse all methods. Keep the same
   filters when using the returned `next_offset` as `offset`.
2. Choose the installed method. Call the tool again with `installation_id`,
   `contribution`, and `method` exactly as listed. Drop `query` and `offset`.
   For installation scope omit `target`. For another scope give `target` with
   the listed `scope` and the exact `reference` of the user's intended object.
   Resolve ambiguity first.
3. Read `method_json` for the input schema and output shape. Use the exact
   returned `action` string as the first argument of `Event` and a map of
   method input fields as the second. Bind intended user inputs explicitly.
   Add `?areComponentsValid` to check the fields this method needs.
   The identifier belongs only to this run. Never copy an earlier identifier.
4. Label the button with its concrete effect and target. A command requires
   confirmation. No method runs just because an interface appears.
5. Read results under `$/data/operations/<action>`, replacing the entire
   placeholder with the returned identifier. The record contains `status`
   and success `data`, failure `error`, or in-flight `chunk` for a stream.
   Label fixed values as observed before the change. For live status bind
   the returned value. Never initialize or edit this subtree.

For a command on a selected result, derive the
current record with `lookup` on the same filtered rows, gate the command
with `?required` on that record and bind its fields into the method input.
Include any expected revision from that record. Show the target and effect
of the command before confirmation. A hidden key alone is insufficient.

If discovery is declined or the method cannot be identified, omit its button
and explain what is missing. A follow-up message cannot authorize a command.
Never represent a selection as an executed action.

For a plain follow-up, send just the selected record ID. This example makes
no installed call. An installed command must instead use the captured action
and its actual input schema from step 3.

```a2ui render
root = Column([list, send])
$/data/reviews = [{id:"r1",title:"First draft"},{id:"r2",title:"Second draft"}]
$/draft/id = ""
choice = {field:"id",value:$/draft/id}
list = DataTable("Reviews", [{field:"title",label:"Draft",kind:"rowHeader"}], $/data/reviews, choice)
current = lookup($/data/reviews, choice)
send = Button(label, "primary", Event("followup", {message:"Discuss the selected review",payload:{id:get(current,"id")}}), ?required(current,"Choose a review."))
label = Text("Discuss this review")
```

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• DataTable(label, columns (static), rows, selection? (static), visible?)
  - label: Represents a string
  - columns: List of maps with keys:
    * field - A JSON Pointer within each row, such as measurement/value.
    * label - Represents a string
    * kind - Use rowHeader for the row identity, or quantity for numbers and exact decimal strings. Name the quantity's unit in the label.
  - rows: An array of records or a binding to rows in the data model.
  - selection: Map with keys:
    * field - Unique keys matching the selection type. Use nonempty text for IDs or safe integers for samples.
    * value - Bind below /draft. Empty text clears a text key. A numeric key stays selected.
• Facts(entries (static), visible?)
  - entries: Labeled scalar values for a record detail.
    List of maps keys:
    * label - Represents a string
    * value - A value that can be a literal, a path, or a function call returning any type.
• TextField(label, value, placeholder?, variant? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The text label for the input field.
  - value: The value of the text field.
  - placeholder: The placeholder text for the input field.
  - variant: Number inputs edit strings. Never request secrets. Must be one of: 'longText', 'number', 'shortText'
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• areComponentsValid(componentIds)
  - Description: Check the named inputs in the current data scope, including unfinished edits. Use their IDs as strings.
• filter(items, field, op, value)
  - Description: Match a field by exact value (is), choice membership (in), or numeric comparison.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - value: A value that can be a literal, a path, or a function call returning any type.
• get(record, field)
  - Description: Read a row-relative field, or null if the record or field is missing.
• lookup(items, selection)
  - Description: Resolve the unique selected record within these rows. Missing selections block actions using them.
  - items: A value that can be a literal, a path, or a function call returning any type.
