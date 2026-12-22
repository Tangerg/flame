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
