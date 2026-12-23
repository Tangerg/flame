# Edit a checklist or line items

For fixed tasks that only need ticking, use CheckBox with the actual
task label. Add editing or move buttons only if requested.
For reorderable tasks, use a template over a draft list. Each record needs a distinct immutable
string id. Relative bindings edit the current item. An action takes the
quoted list path and the row's $id. Only @index() depends on position.

```a2ui render
root = Column([progress, tasks])
$/draft/tasks = [{id:"design",label:"Sketch",done:false},{id:"review",label:"Review",done:false}]
count = aggregate($/draft/tasks,"count")
doneCount = aggregate($/draft/tasks,"count","done")
progress = ProgressIndicator("Completed", doneCount, max=count)
tasks = List(_template($/draft/tasks, task))
task = Row([done, name, moves], align="center")
done = CheckBox("Done", $done)
name = TextField("Task", $label, weight=1)
moves = ButtonGroup([up, down], "Move task")
up = Button(upLabel, "borderless", move("/draft/tasks", $id, "up"), disabled=equals(@index(),0))
upLabel = Text("Move up")
down = Button(downLabel, "borderless", move("/draft/tasks", $id, "down"), disabled=equals(@index(),subtract(count,1)))
downLabel = Text("Move down")
```

Use `append("/draft/tasks",{label:"New task",done:false})` or
`remove("/draft/tasks",$id)` only when requested. Append supplies the ID.
Never edit projections or source records. Count with a field counts truthy
values. Use `aggregate($/draft/items,"sum","price","quantity")` for a
weighted total. ProgressIndicator tracks completed work. Meter shows shares.

## Additional signatures

• List(children, direction?*, align?*, weight?*, visible?)  direction="vertical"|"horizontal"  align="start"|"center"|"end"|"stretch"
• CheckBox(label, value, weight?*, disabled?, visible?, checks?*)
• Row(children, justify?*, align?*, weight?*, visible?)  justify="center"|"end"|"spaceAround"|"spaceBetween"|"spaceEvenly"|"start"|"stretch"  align="start"|"center"|"end"|"stretch"
• ButtonGroup(children, label, visible?)
• append(path, item)
• remove(path, id)
• move(path, id, direction)  direction="up"|"down"
• @index(offset?)
• aggregate(items, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• pluralize(value, zero?, one?, two?, few?, many?, other)
• formatString(value)
