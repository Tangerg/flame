# Edit a checklist or line items

For fixed tasks give each a CheckBox. Prefer a short direct binding.
Add editing or move buttons only if requested.

```a2ui render
root = Column([sketch, review, progress])
$/draft/sketch = false
sketch = CheckBox("Sketch", $/draft/sketch)
$/draft/review = false
review = CheckBox("Review", $/draft/review)
done = add(select($/draft/sketch,1,0),select($/draft/review,1,0))
progress = ProgressIndicator("Completed", done, max=2)
```

For editable or reorderable rows declare a named draft list once.
Give each row a distinct immutable nonempty string id. Initialize all
editable fields. Bind each input to one relative field. Use the quoted
list path and $id for actions. Only @index() depends on position.

```a2ui render
root = Column([tasks, summary, progress])
$/draft/tasks = [{id:"design",label:"Sketch",done:false},{id:"review",label:"Review",done:false}]
tasks = List(_template($/draft/tasks, task))
task = Row([name, done, moves], align="center")
name = TextField("Task", $label, weight=1)
done = CheckBox("Done", $done)
count = aggregate($/draft/tasks,"count")
doneCount = aggregate($/draft/tasks,"count","done")
summary = Sentence([doneCount, " of ", count, " ready"])
progress = ProgressIndicator("Progress", doneCount, max=count)
moves = ButtonGroup([up, down], "Move task")
up = Button(Text("Move up"), variant="borderless", action=move("/draft/tasks", $id, "up"), disabled=equals(@index(),0))
down = Button(Text("Move down"), variant="borderless", action=move("/draft/tasks", $id, "down"), disabled=equals(@index(),subtract(count,1)))
```

Count with a field counts truthy values. For weighted items, pair each
count with its label and show the full total before row actions.
Use the same units throughout. Empty sums have no value. Show zero for
an empty list when the total is defined as zero.

```a2ui render
root = Column([rows, total, reset])
$/draft/items = [{id:"a",name:"Tent (3 kg)",kg:3,n:1},{id:"b",name:"Pad (1 kg)",kg:1,n:2}]
rows = List(_template($/draft/items, row))
row = Row([amount, drop],align="center")
amount = NumberField($name,$n,0,8,weight=1)
sum = aggregate($/draft/items,"sum","kg","n")
total = Metric("Weight",select(equals(aggregate($/draft/items,"count"),0),0,sum),"kg")
drop = Button(Text("Remove"),variant="borderless",action=remove("/draft/items",$id))
reset = Button(Text("Reset"),action=resetDraft())
```

Only append when requested. `append("/draft/tasks",{label:"New task",done:false})`
supplies the ID. Never edit projections or source records.
