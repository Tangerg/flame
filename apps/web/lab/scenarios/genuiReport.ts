const noteCheck = '?length($/draft/note, 6, _, "Enter a review note of at least six characters.")';
const thresholdCheck =
  '?numeric($/draft/threshold, 0.25, _, "Choose a confidence threshold of at least 0.25.")';
const sourceCheck =
  '?and([$/draft/reviewedSources, true], "Confirm that you reviewed the source documents before submitting this review.")';

export function review(validation = false, title = "Release 9007199254740993") {
  return `root = Column([title, note, threshold, ${validation ? "reviewedSources, " : ""}send, dialog, reset])
title = Text($/data/title)
$/data/title = ${JSON.stringify(title)}
$/draft/note = "original"
$/draft/portal = "${validation ? "Original source note" : ""}"
$/draft/threshold = 0.375
note = TextField("Review note", $/draft/note${validation ? ", " + noteCheck : ""})
threshold = Slider("Review confidence threshold", 0, 1, $/draft/threshold${validation ? ", " + thresholdCheck : ""})
${
  validation
    ? `$/draft/reviewedSources = true
reviewedSources = CheckBox("I checked the source documents", $/draft/reviewedSources, ${sourceCheck})`
    : ""
}
send = Button(caption, "primary", Event("followup", {message: "Review this", payload: {note: $/draft/note}})${validation ? ', ?areComponentsValid(["note", "threshold", "reviewedSources"], "Check the review.")' : ""})
caption = Text("Send review")
dialog = Dialog("Open captured dialog", portalNote)
portalNote = TextField("Portal note", $/draft/portal${validation ? ', _, "longText", ?length(6, _, "Enter at least six characters about the source review.")' : ""})
reset = Button(resetCaption, "borderless", Event("resetDraft"))
resetCaption = Text("Reset review")
`;
}

export const monthly = `root = Column([parameter, query, metrics, table, chart, detail, submit, line])
$/data/months = [{month:"2026-01",change:"6731"}, {month:"2026-02",change:"-4970"}, {month:"2026-03",change:"8260"}, {month:"2026-04",change:""}, {month:"2026-05",change:"10120"}]
$/draft/threshold = 7500
$/draft/search = ""
$/draft/month = ""
parameter = Slider("Alert threshold (records)", 0, 20000, $/draft/threshold, 20000)
query = Search("Filter months", $/draft/search)
hits = filter(search($/data/months, $/draft/search), "change", "gte", $/draft/threshold)
choice = {field:"month", value:$/draft/month}
current = lookup(hits, choice)
metrics = Grid([count, total, average], 3)
count = Metric("Matching months", aggregate(hits, "count"))
total = Metric("Total change", aggregate(hits, "sum", "change"), "records")
average = Metric("Average change", round(aggregate(hits, "avg", "change"), 1), "records")
table = DataTable("Matching changes", [{field:"month", label:"Month", kind:"rowHeader"}, {field:"change", label:"Change (records)", kind:"quantity"}], hits, choice)
chart = BarChart("Largest changes first", "month", "change", sort(hits, "change", "desc", "quantity"), choice)
detail = Facts([{label:"Selected month", value:get(current, "month")}, {label:"Change (records)", value:get(current, "change")}], required(current))
submit = Button(caption, _, Event("followup", {message:"Review this month", payload:{threshold:$/draft/threshold, month:get(current,"month")}}), _, not(areComponentsValid(["parameter"])), _, ?required(current, "Select a matching month."))
caption = Text("Review selected month")
line = LineChart("Full period, including months below the threshold", "month", "change", $/data/months, _, $/draft/threshold)
`;

export const tasks = `root = Column([status, items, controls, statusFilter, remaining, finished])
$/draft/tasks = [{id:"usage",label:"Check usage",done:true},{id:"budget",label:"Confirm budget",done:false}]
$/draft/display = ["pending","done"]
doneCount = aggregate($/draft/tasks, "count", "done")
status = Metric("Completed", doneCount)
items = List(_template($/draft/tasks, task))
task = Column([editor, commands])
editor = Row([done, name])
name = TextField("Task", $label)
done = CheckBox("Completed", $done)
commands = ButtonGroup([up, down, removeTask], "Reorder tasks")
up = Button(upLabel, "borderless", move("/draft/tasks", $id, "up"), _, equals(@index(), 0))
upLabel = Text("Move up")
down = Button(downLabel, "borderless", move("/draft/tasks", $id, "down"), _, compare(@index(), subtract(aggregate($/draft/tasks,"count"), 1), "gte"))
downLabel = Text("Move down")
removeTask = Button(delLabel, "borderless", remove("/draft/tasks", $id))
delLabel = Text("Delete")
controls = ButtonGroup([addTask, reset], "Edit tasks")
addTask = Button(addLabel, _, append("/draft/tasks", {label:"New task", done:false}))
addLabel = Text("Add task")
reset = Button(resetLabel, "borderless", Event("resetDraft"))
resetLabel = Text("Reset tasks")
statusFilter = ChoicePicker("Show task summaries", "multipleSelection", [{label:"Pending",value:"pending"},{label:"Completed",value:"done"}], $/draft/display, "chips")
columns = [{field:"label",label:"Task",kind:"rowHeader"}]
remaining = DataTable("Pending", columns, filter($/draft/tasks, "done", "is", false), _, contains($/draft/display, "pending"))
finished = DataTable("Completed", columns, filter($/draft/tasks, "done", "is", true), _, contains($/draft/display, "done"))
`;

export const budget = `root = Column([total, items, commands, largest])
$/draft/costs = [{id:"hosting",label:"Hosting",amount:"80",months:3}, {id:"storage",label:"Storage",amount:"20",months:6}]
projection = aggregate($/draft/costs, "sum", "amount", "months")
total = Metric("Projected cost", projection, "USD")
items = List(_template($/draft/costs, cost))
cost = Card(fields)
fields = Column([title, inputs, breakdown, actions])
inputs = Grid([amount, months], 2)
title = TextField("Item", $label)
amount = TextField("Monthly cost (USD)", $amount, _, "number", ?numeric($amount, 0, _, "Enter a nonnegative amount."))
months = NumberField("Months", $months, 1, 12)
itemCost = multiply($amount, $months)
breakdown = Grid([subtotal, share], 2)
subtotal = Metric("Subtotal", itemCost, "USD")
share = Metric("Share of budget", round(multiply(divide(itemCost, projection), 100), 1), "%")
actions = ButtonGroup([up, drop], "Edit item")
up = Button(upLabel, "borderless", move("/draft/costs", $id, "up"), _, equals(@index(), 0))
upLabel = Text("Move up")
drop = Button(dropLabel, "borderless", remove("/draft/costs", $id))
dropLabel = Text("Remove item")
commands = ButtonGroup([addItem, reset], "Edit budget")
addItem = Button(addLabel, _, append("/draft/costs", {label:"New item", amount:"0", months:1}))
addLabel = Text("Add item")
reset = Button(resetLabel, "borderless", Event("resetDraft"))
resetLabel = Text("Reset budget")
largest = DataTable("Top two monthly costs", [{field:"label",label:"Item",kind:"rowHeader"},{field:"amount",label:"Monthly cost (USD)",kind:"quantity"}], slice(sort($/draft/costs, "amount", "desc", "quantity"), 0, 2))
`;

export const sources = `root = Column([table, chart])
$/data/sources = [
  {label: "Report A", state: "current", evidence: {excerpt: "420.00", revision: 1, page: 2}, measurement: {value: "420.00"}},
  {label: "Report B", state: "recheck", evidence: {excerpt: "310.00", revision: 1, page: 1}, measurement: {value: ""}},
  {label: "Monthly measurements from the northern observation network · 北部观测网络月度测量汇总", state: "current", evidence: {excerpt: "9007199254740993.00", revision: 2, page: 4}, measurement: {value: "9007199254740993.00"}}
]
table = DataTable("Reported measurements", [
  {field: "label", label: "Source", kind: "rowHeader"}, {field: "state", label: "Source state"},
  {field: "measurement/value", label: "Distance (m)", kind: "quantity"},
  {field: "evidence/excerpt", label: "Source text"}, {field: "evidence/revision", label: "Revision"}, {field: "evidence/page", label: "Page"}
], $/data/sources)
chart = BarChart("Measured distance (m)", "label", "measurement/value", $/data/sources)
`;

export const local = `root = Column([headline, settings, totals, actions, notice, details, submit])
$/draft/seats = 3
$/draft/annual = false
$/draft/detail = false
$/draft/tasks = [{label:"Check usage",done:true},{label:"Confirm budget",done:false}]
$/data/rate = 12
headline = Row([icon, title, status])
icon = Icon("star")
title = Text("**Workspace plan**")
status = Badge(select($/draft/annual, "Annual", "Monthly"), "accent")
settings = Grid([seats, annual], 2)
seats = Slider("Seats", 1, 20, $/draft/seats, 19)
annual = Switch("Annual billing", $/draft/annual)
totals = Grid([estimate, progress])
estimate = Metric("Estimate", multiply(multiply($/draft/seats, $/data/rate), select($/draft/annual, 12, 1)), "USD")
progress = ProgressIndicator("Seat allocation", $/draft/seats, 20)
actions = ButtonGroup([add, preset, toggle, reset], "Change seats")
add = Button(more, _, adjustValue("/draft/seats", 1, 1, 20), _, compare($/draft/seats, 20, "gte"))
more = Text("Add one")
preset = Button(ten, _, setValue("/draft/seats", 10))
ten = Text("Ten seats")
toggle = Button(open, _, toggleValue("/draft/detail"))
open = Text("Checklist")
reset = Button(clear, _, Event("resetDraft"))
clear = Text("Reset")
notice = Banner("Review the team plan.", "warning", _, compare($/draft/seats, 10, "gte"))
details = Disclosure("Before purchasing", tasks, true, $/draft/detail)
tasks = Column([items, count])
items = List(_template($/draft/tasks, task))
task = CheckBox($label, $done)
count = Metric("Completed", aggregate($/draft/tasks, "count", "done"))
submit = Button(send, "primary", Event("followup", {message:"Review plan", payload:{seats:$/draft/seats, annual:$/draft/annual}}), ?areComponentsValid(["seats", "annual"], "Check the plan."))
send = Text("Review plan")
`;

export const forms = `root = Column([region, services, startDate, endDate, send])
$/draft/region = ["north"]
$/draft/services = ["shipping"]
$/draft/start = "2026-06-01"
$/draft/end = "2026-06-08"
region = ChoicePicker("Region", "mutuallyExclusive", [{label:"North",value:"north"},{label:"South",value:"south"}], $/draft/region)
services = ChoicePicker("Services", "multipleSelection", [{label:"Shipping",value:"shipping"},{label:"Insurance",value:"insurance"},{label:"Returns",value:"returns"}], $/draft/services, "chips", true)
startDate = DateTimeInput($/draft/start, true, false, "2026-05-01", "2026-10-31", "Start")
endDate = DateTimeInput($/draft/end, true, false, _, _, "End", ?dateIsBeforeOrEqual($/draft/start, $/draft/end,"Select an end date on or after the start."))
send = Button(label, "primary", Event("followup", {message:"Review services", payload:{region:$/draft/region, services:$/draft/services, start:$/draft/start, end:$/draft/end}}), ?areComponentsValid(["region", "services", "startDate", "endDate"],"Check the date range."))
label = Text("Review services")
`;

export const numbers = `root = Column([units, controls, ratio, total, average, zero, exact, submit])
$/draft/units = "12"
$/data/empty = []
units = TextField("Units", $/draft/units, _, "number", ?required($/draft/units, "Enter the unit count."))
controls = ButtonGroup([add, reset], "Edit units")
add = Button(addLabel, _, adjustValue("/draft/units", 1), ?areComponentsValid(["units"], "Enter the unit count."))
addLabel = Text("Add one")
reset = Button(resetLabel, _, Event("resetDraft"))
resetLabel = Text("Reset")
ratio = Metric("Cost per unit", divide(120, $/draft/units), "USD")
total = Metric("Twice the count", multiply($/draft/units, 2))
average = Metric("Average of empty list", aggregate($/data/empty, "avg"))
zero = Metric("Count of empty list", aggregate($/data/empty, "count"))
exact = Metric("Larger exact reading", select(compare("9007199254740993", "9007199254740992", "gt"), "9007199254740993", "9007199254740992"))
submit = Button(label, "primary", Event("followup", {message:"Review units", payload:{units:$/draft/units}}), ?areComponentsValid(["units"], "Check the unit count."))
label = Text("Review units")
`;

export const scopes = `root = Column([settings, submit, items, reset])
$/draft/note = ""
$/draft/lines = [{name:"North", quantity:3}, {name:"South", quantity:7}]
settings = Tabs([{title:"Summary",child:summary}, {title:"Notes",child:note}])
summary = Text("Add a note on the Notes tab before submitting.")
note = TextField("Shared note", $/draft/note, _, "longText", ?required($/draft/note, "Enter a note."))
submit = Button(send, "primary", Event("followup", {message:"Review note", payload:{note:$/draft/note}}), ?areComponentsValid(["note"], "Check the note."))
send = Text("Send note")
items = List(_template($/draft/lines, line))
line = Row([quantity, review])
quantity = Slider($name, 0, 10, $quantity, 10, ?numeric($quantity, 2, _, "Choose at least two."))
review = Button(region, _, Event("followup", {message:"Review quantity", payload:{name:$name, quantity:$quantity}}), ?areComponentsValid(["quantity"], "Check the quantity."))
region = Text($name)
reset = Button(clear, _, Event("resetDraft"))
clear = Text("Reset")
`;

export const GENUI_REPORT = [
  "## Plugin delivery review",
  "The package contents and component activation were verified.",
  "```a2ui render",
  review(false, "Captured delivery review") + "```",
  "You can send a note above or reply in the chat.",
  "  ```a2ui render",
  '  root = Text("The review stays in this conversation.")',
  "  ```",
].join("\n");
