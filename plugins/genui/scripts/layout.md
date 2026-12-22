# Layout and repeated rows

Use a few columns in a Grid. Use a Disclosure for supporting detail.
A list template creates one instance per item. Each relative binding edits
only its row. Read-only lists under `$/data` cannot host relative edits.
Use `@index()` for the zero-based position, never for durable identity.
For totals in a list, see `references/calculations.md`.

```a2ui render
root = Column([tasks, completed])
$/draft/tasks = [{label:"Read", done:true}, {label:"Approve", done:false}]
tasks = List(_template($/draft/tasks, task))
task = CheckBox($label, $done)
completed = Metric("Completed", aggregate($/draft/tasks, "count", "done"))
```

Keep icon names literal and give icon-only controls a label. Use Image
only with existing inline raster data and a meaningful description.
External images, scripts, arbitrary SVG and links as actions are unavailable.
