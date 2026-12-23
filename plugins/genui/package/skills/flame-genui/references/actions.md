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
   method input fields as the second. With fixed arguments, omit field
   validation. For values the user edits, bind the inputs explicitly and
   pass only their component IDs to `?areComponentsValid`. Text labels and
   record summaries cannot receive input.
   The identifier belongs only to this run. Never copy an earlier identifier.
4. Label the button with its concrete effect and target. A command requires
   confirmation. No method runs just because an interface appears.
5. Read results under `$/data/operations/<action>`, replacing the entire
   placeholder with the returned identifier. The record contains `status`
   and success `data`, failure `error`, or in-flight `chunk` for a stream.
   Label fixed values as observed before the change. For live status bind
   the returned value. Never initialize or edit this subtree.

Wrap content that needs a successful response with OperationResult. Use
the actual action ID in the button, result and data path. A refresh hides
the previous result. Never copy this example ID. For a handoff retrieve the
selection from the currently visible rows. The user reviews the exact
message and payload before sending. Continue from the submitted fields in
a new answer. Keep unsubmitted edits private. Rebind methods in the new run.

```a2ui render
root = Column([read, result])
read = Button(readLabel,action=Event("op_0123456789abcdef",{}))
readLabel = Text("Load reviews")
result = OperationResult("op_0123456789abcdef", loaded)
loaded = Column([searchBox,table,send])
$/draft/query = ""
$/draft/id = ""
searchBox = Search("Find a review",$/draft/query)
rows = search($/data/operations/op_0123456789abcdef/data/reviews,$/draft/query)
choice = {field:"id",value:$/draft/id}
table = DataTable("Reviews",[{field:"title",label:"Title"},{field:"status",label:"Status"}],rows,selection=choice)
record = lookup(rows,choice)
send = Button(sendLabel,action=Event("followup",{message:"Discuss this review",payload:{id:get(record,"id"),revision:get(record,"revision")}}),?required(record,"Select a review."))
sendLabel = Text("Send ID and revision")
```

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
list = DataTable("Reviews", [{field:"title",label:"Draft",kind:"rowHeader"}], $/data/reviews, selection=choice)
current = lookup($/data/reviews, choice)
send = Button(label, "primary", Event("followup", {message:"Discuss the selected review",payload:{id:get(current,"id")}}), ?required(current,"Choose a review."))
label = Text("Discuss this review")
```

## Additional signatures

• Facts(entries (static), visible?)
• lookup(items, selection)
• get(record, field)
• DataTable(label, columns (static), rows, selection? (static), visible?)
• OperationResult(actionId (static), child (component ID), visible?)
• filter(items, field, op, value)  op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"|"is"|"in"
• search(items, query)
• Search(label, value, placeholder?, weight? (static), disabled?, visible?, checks? (static))
• areComponentsValid(componentIds)
