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

export const monthly = `root = Column([search, parameter, table, chart, line, summary, source, submit])
$/data/excerpt = "January: 6,731 more records."
$/data/months = [{month: "2026-01", change: "6731"}, {month: "2026-02", change: "-4970"}, {month:"2026-03",change:"8260"}, {month:"2026-04",change:""}, {month:"2026-05",change:"10120"}]
$/draft/threshold = 7500
$/draft/search = ""
$/draft/month = ""
search = Search("Filter months", $/draft/search)
table = DataTable("Changes by month", [{field: "month", label: "Month", kind: "rowHeader"}, {field: "change", label: "Change (records)", kind: "quantity"}], $/data/months, "month", $/draft/month, $/draft/search)
chart = BarChart("Monthly change (records)", "month", "change", $/data/months, "month", $/draft/month, $/draft/search, $/draft/threshold)
line = LineChart("Monthly trend", "month", "change", $/data/months, "month", $/draft/month, $/draft/search, $/draft/threshold)
summary = Sparkline("Full period", "month", "change", $/data/months)
source = Evidence("January activity log", "Revision 1 · page 2 · line 4", $/data/excerpt)
parameter = Slider("Alert threshold (records)", 0, 20000, $/draft/threshold, 20000)
submit = Button(caption, _, Event("followup", {message: "Review this threshold", payload: {threshold: $/draft/threshold, month: $/draft/month}}), ?areComponentsValid(["parameter"], "Check the alert threshold."))
caption = Text("Review threshold")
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
