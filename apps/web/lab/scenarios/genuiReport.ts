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
chart = Plot("Largest changes first", "month", [{kind:"bar",field:"change",label:"Change (records)"}], sort(hits, "change", "desc", "quantity"), _, choice)
detail = Facts([{label:"Selected month", value:get(current, "month")}, {label:"Change (records)", value:get(current, "change")}], required(current))
submit = Button(caption, _, Event("followup", {message:"Review this month", payload:{threshold:$/draft/threshold, month:get(current,"month")}}), _, not(areComponentsValid(["parameter"])), _, ?required(current, "Select a matching month."))
caption = Text("Review selected month")
line = Plot("Full period, including months below the threshold", "month", [{kind:"line",field:"change",label:"Change (records)"}], $/data/months, _, _, $/draft/threshold)
`;

export const plot = `root = Column([parameter, chart, detail, overview])
$/data/releases = [{date:"2026-01-30",p50:132,p95:188},{date:"2026-01-02",p50:134,p95:203},{date:"2026-01-01",p50:145,p95:209},{date:"2026-01-12",p50:110},{date:"2026-01-22",p50:104,p95:162}]
$/draft/date = "2026-01-22"
$/draft/target = 170
parameter = Slider("Latency budget (ms)", 100, 240, $/draft/target, 140)
choice = {field:"date",value:$/draft/date}
chart = Plot("Request latency by release (ms)", "date", [{field:"p50",label:"Median",kind:"line"},{field:"p95",label:"P95",kind:"line"}], $/data/releases, "time", choice, $/draft/target, {from:100,to:130,label:"Goal"})
selected = lookup($/data/releases, choice)
p95 = get(selected,"p95")
detail = Facts([{label:"Release",value:get(selected,"date")},{label:"Median (ms)",value:get(selected,"p50")},{label:"P95 (ms)",value:select(required(p95),p95,"Not measured")}],required(selected))
overview = Sparkline("Median by release", "date", "p50", sort($/data/releases, "date", "asc", "text"), choice)
`;

export const intervals = `root = Column([zone, slots, observations])
$/draft/offset = 0
zone = Slider("Shift meeting start (h)", -2, 2, $/draft/offset, 4)
$/data/windows = [{office:"London",start:8,end:16},{office:"Boston",start:13,end:21}]
$/data/series = [{x:1,v:8,b:12},{x:5,v:-3,b:6},{x:7,v:4,b:4},{x:12,v:5,b:1}]
slots = Plot("Working hours (UTC)", "office", [{kind:"range",field:"start",endField:"end",label:"Hours"}], $/data/windows, _, _, _, {from:add(13,$/draft/offset),to:16,label:"Proposed meeting"})
observations = Plot("Residuals by distance (m)", "x", [{kind:"area",field:"v",label:"Estimate"},{kind:"point",field:"b",label:"Observation"}], $/data/series, "number")
`;

export const diagram = `root = Column([radius, circle, measurements, request, note])
$/draft/r = 54
$/draft/node = "api"
radius = Slider("Radius", 10, 68, $/draft/r, 58)
edge = add(150, $/draft/r)
circle = Diagram("Radius and area", 300, 160, [{kind:"circle",x:150,y:80,r:$/draft/r,tone:"accent"},{kind:"line",x:150,y:80,x2:edge,y2:80},{kind:"point",x:150,y:80},{kind:"arc",x:150,y:80,r:$/draft/r,start:270,end:360,tone:"danger",emphasis:true},{kind:"label",x:add(150,divide($/draft/r,2)),y:69,text:"r"}])
measurements = Row([diameter, area], "center")
diameter = Metric("Diameter", multiply(2,$/draft/r), "units")
area = Metric("Area", round(multiply(3.141593,multiply($/draft/r,$/draft/r)),2), "units²")
request = Diagram("Select a request stage", 340, 92, [{kind:"rect",x:10,y:16,width:108,height:54,key:"api",label:"API"},{kind:"label",x:64,y:43,text:"API"},{kind:"arrow",x:126,y:43,x2:214,y2:43,emphasis:equals($/draft/node,"db")},{kind:"rect",x:222,y:16,width:108,height:54,key:"db",label:"Storage"},{kind:"label",x:276,y:43,text:"Storage"},{kind:"polyline",points:[{x:276,y:72},{x:276,y:84},{x:64,y:84},{x:64,y:72}]}], {value:$/draft/node})
note = Text(select(equals($/draft/node,"db"),"Read the record.","Validate the request."), _, _, required($/draft/node))
`;

export const geometry = `root = Column([radius, area, reset])
$/draft/r = 30
radius = Slider("Radius", 10, 70, $/draft/r, steps=60, playback="motion", diagram=drawing, handle={axis:"radius",x:110,y:90})
edge = add(110,$/draft/r)
drawing = Diagram("Drag the point on the circle",220,180,[{kind:"circle",x:110,y:90,r:$/draft/r,tone:"accent"},{kind:"circle",x:110,y:90,r:30},{kind:"dimension",x:110,y:90,x2:edge,y2:90,text:"r"},{kind:"point",x:110,y:90}])
area = Metric("Area relative to the initial circle",round(power(divide($/draft/r,30),2),2),"×")
reset = Button(caption, action=Event("resetDraft"))
caption = Text("Reset radius")
`;

export const bearings = `root = Column([direction, note])
$/draft/angle = 30
direction = Slider("Angle", 0, 90, $/draft/angle, steps=9, playback="steps",diagram=compass, handle={axis:"x",x:25,y:164,scale:2})
x = add(60,multiply(80,cosDeg($/draft/angle)))
y = add(40,multiply(80,sinDeg($/draft/angle)))
compass = Diagram("Clockwise from the east",250,190,[{kind:"polygon",points:[{x:60,y:40},{x:x,y:40},{x:x,y:y}]},{kind:"line",x:60,y:40,x2:155,y2:40,dashed:true},{kind:"angle",x:60,y:40,r:32,start:0,end:$/draft/angle},{kind:"arrow",x:60,y:40,x2:x,y2:y,tone:"accent"},{kind:"callout",x:x,y:y,x2:175,y2:90,text:"Tip"}])
note = Metric("Bearing",round(atan2Deg(subtract(y,40),subtract(x,60)),1),"°")
`;

export const orbit = `root = Column([position,angle])
$/draft/end = 180
position = Slider("Sweep",10,360,$/draft/end,steps=35,playback="motion",diagram=path, handle={axis:"y",x:15,y:10,scale:0.4})
samples = sequence(0,$/draft/end,10)
cosines = derive(samples,"c","cosDeg",{field:"value"})
sines = derive(cosines,"s","sinDeg",{field:"value"})
dx = derive(sines,"dx","multiply",{field:"c"},75)
dy = derive(dx,"dy","multiply",{field:"s"},55)
xs = derive(dy,"x","add",{field:"dx"},120)
rows = derive(xs,"y","add",{field:"dy"},80)
path = Diagram("Orbital trace",220,170,[{kind:"trace",rows:rows,xField:"x",yField:"y",tone:"accent"},{kind:"point",x:120,y:80}])
angle = Metric("Sweep angle",$/draft/end,"°")
`;

export const precision = `root = Column([small,exact])
small = Plot("Trace concentrations", "id", [{kind:"line",field:"value",label:"Fraction"}], [{id:"A",value:"1e-313"},{id:"B",value:"1.1e-313"}])
exact = Plot("Counts near the limit", "id", [{kind:"bar",field:"value",label:"Count"}], [{id:"A",value:"9007199254740992"},{id:"B",value:"9007199254740993"}], _, _, "9007199254740993")
`;

export const comparison = `root = Column([prose, sample, unchanged])
prose = Diff("Release note", "更新后可能解决预览问题。", "更新后可以正确显示图片预览。")
sample = Diff("Retry limit", "const attempts = 2;\\nreturn attempts;\\n", "const attempts = 3;\\nreturn attempts;\\n", "ts")
unchanged = Diff("No edits", "Same", "Same")
`;

export const images = `root = Column([after, preview, capture, mismatch, absent, future, external])
$/draft/after = false
after = Switch("Show revision", $/draft/after)
preview = Image(select($/draft/after, "input:2", "input:1"), select($/draft/after, "Revised", "Original"))
capture = Image("tool:capture:1", "Tool capture")
mismatch = Image("tool:capture:2", "Mislabeled image")
absent = Image("input:3", "Missing input")
future = Image("output:1", "Later output")
external = Image("https://example.invalid/image.png", "External source")
`;

export const shares = `root = Column([inputs, total, comparison, first, second, reset])
$/draft/rent = 800
$/draft/meals = 200
inputs = Grid([rent, meals])
rent = NumberField("Rent (USD)", $/draft/rent, 0, 10000)
meals = NumberField("Meals (USD)", $/draft/meals, 0, 10000)
sum = add($/draft/rent, $/draft/meals)
total = Metric("Total budget", sum, "USD", baseline={label:"Change from last month",value:1000})
comparison = Text(select(compare($/draft/rent, $/draft/meals, "gt"), "Rent costs more", select(compare($/draft/rent, $/draft/meals, "lt"), "Meals cost more", "Equal costs")))
first = Meter("Rent", $/draft/rent, sum)
second = Meter("Meals", $/draft/meals, sum)
reset = Button(caption, action=Event("resetDraft"))
caption = Text("Reset amounts")
`;

export const allocation = `root = Column([limit, used, progress, ratio, capacity, missing])
$/draft/total = 15
$/draft/packed = 6
limit = Slider("Order size", 0, 20, $/draft/total, steps=20)
used = Slider("Packed", 0, 20, $/draft/packed, steps=20)
progress = ProgressIndicator("Order progress", $/draft/packed, max=$/draft/total)
ratio = Metric("Packed fraction", round(multiply(100, divide($/draft/packed, $/draft/total)), 2), "%")
capacity = Meter("Box capacity", $/draft/packed, 12)
missing = ProgressIndicator("Previous order", $/data/last)
`;

export const routes = `root = Column([query, matches, detail])
$/draft/q = ""
$/draft/key = ""
query = Search("Find a route", $/draft/q)
$/data/routes = [{route:"A",km:20},{route:"B",km:90},{route:"C",km:30}]
filtered = search($/data/routes, $/draft/q)
choice = {field:"route",value:$/draft/key}
matches = DataTable("Routes", [{field:"route",label:"Route",kind:"rowHeader"},{field:"km",label:"Distance (km)",kind:"quantity"}], filtered, selection=choice)
selected = lookup(filtered, choice)
detail = Text(select(compare(get(selected,"km"),50,"gt"),"Long route","Short route"), visible=required(selected))
`;

export const tasks = `root = Column([status, progress, items, controls, statusFilter, remaining, finished])
$/draft/tasks = [{id:"usage",label:"Check usage",done:true},{id:"budget",label:"Confirm budget",done:false}]
$/draft/display = ["pending","done"]
doneCount = aggregate($/draft/tasks, "count", "done")
status = Metric("Completed", doneCount)
progress = ProgressIndicator("Task progress", doneCount, max=aggregate($/draft/tasks, "count"))
items = List(_template($/draft/tasks, task))
task = Row([done, name, commands], align="center")
name = TextField("Task", $label, weight=1)
done = CheckBox("Completed", $done)
commands = ButtonGroup([up, down, removeTask], "Reorder tasks")
up = Button(upLabel, "borderless", move("/draft/tasks", $id, "up"), disabled=equals(@index(), 0))
upLabel = Text("Move up")
down = Button(downLabel, "borderless", move("/draft/tasks", $id, "down"), disabled=compare(@index(), subtract(aggregate($/draft/tasks,"count"), 1), "gte"))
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
share = Meter("Share of budget", itemCost, projection)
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
chart = Plot("Measured distance (m)", "label", [{kind:"bar",field:"measurement/value",label:"Distance (m)"}], $/data/sources)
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
progress = Meter("Seat allocation", $/draft/seats, 20)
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

export const choices = `root = Column([delivery, destination, methods, extras, send])
$/draft/delivery = ["pickup"]
$/draft/destination = ["lyon"]
$/draft/methods = ["train"]
$/draft/extras = ["returns"]
delivery = ChoicePicker("Delivery", "mutuallyExclusive", [{label:"Pick up",value:"pickup"},{label:"Courier",value:"courier"}], $/draft/delivery, "chips")
destination = ChoicePicker("City", "mutuallyExclusive", [{label:"Lyon",value:"lyon"},{label:"Montréal",value:"montreal"},{label:"Zürich",value:"zurich"},{label:"Berlin",value:"berlin"}], $/draft/destination, filterable=true)
methods = ChoicePicker("Transport", "multipleSelection", [{label:"Train",value:"train"},{label:"Cargo bike",value:"bike"},{label:"Express van",value:"van"}], $/draft/methods, filterable=true, ?required($/draft/methods,"Choose a mode of transport."))
extras = ChoicePicker("Services", "multipleSelection", [{label:"Returns",value:"returns"},{label:"Notify the recipient when the parcel is ready for pickup",value:"notify"},{label:"Insurance",value:"insurance"}], $/draft/extras, "chips", true)
send = Button(label, "primary", Event("followup", {message:"Review delivery", payload:{delivery:$/draft/delivery, city:$/draft/destination, transport:$/draft/methods, extras:$/draft/extras}}), ?areComponentsValid(["delivery", "destination", "methods", "extras"],"Check delivery options."))
label = Text("Review delivery")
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
  "```a2ui render",
  plot + "```",
  "  ```a2ui render",
  '  root = Text("The review stays in this conversation.")',
  "  ```",
].join("\n");

export const plans = `root = Column([hours, total, result, savings, detail, reset])
$/draft/hours = 12
hours = Slider("Hours per day", 0, 24, $/draft/hours, 24)
$/data/prices = [{plan:"A",rate:0.5,offer:2400},{plan:"B",rate:0.8,offer:3000}]
$/draft/plan = "B"
cost = derive($/data/prices,"annual","multiply",{field:"rate"},multiply(365,$/draft/hours))
offers = derive(cost,"savings","subtract",{field:"annual"},{field:"offer"})
choice = {field:"plan",value:$/draft/plan}
current = lookup(offers,choice)
change = get(current,"savings")
total = Grid([usage,offer],2)
usage = Metric("Usage per year", round(get(current,"annual"),2), "USD", baseline={label:"vs annual offer",value:get(current,"offer")}, visible=required(current))
offer = Metric("Fixed annual offer", get(current,"offer"), "USD", visible=required(current))
result = Text(select(compare(change,0,"gt"),"The annual offer costs less.",select(compare(change,0,"lt"),"Pay as you go costs less.","Both cost the same.")), visible=required(current))
savings = Plot("Annual savings by plan (USD)", "plan", [{kind:"bar",field:"savings",label:"Savings"}], sort(offers,"savings","desc","quantity"), selection=choice)
detail = Facts([{label:"Plan",value:get(current,"plan")},{label:"Hourly rate (USD)",value:get(current,"rate")}],required(current))
reset = Button(caption,"borderless",Event("resetDraft"))
caption = Text("Reset comparison")
`;

export const teams = `root = Column([days, total, chart, detail, send])
$/draft/days = 2
days = NumberField("Days", $/draft/days, 1, 14)
$/data/shifts = [{team:"Blue",hours:4},{team:"Red",hours:3},{team:"Blue",hours:2}]
$/draft/team = "Blue"
choice = {field:"key",value:$/draft/team}
coverage = derive($/data/shifts,"total","multiply",{field:"hours"},$/draft/days)
groups = groupBy(coverage,"team","sum","total")
ranked = sort(groups,"value","asc","quantity")
current = lookup(ranked,choice)
total = Metric("Combined hours", aggregate(groups,"sum","value"), "h")
chart = DataTable("Coverage by team", [{field:"key",label:"Team",kind:"rowHeader"},{field:"value",label:"Hours",kind:"quantity"}], ranked, choice)
detail = Facts([{label:"Team",value:get(current,"key")},{label:"Hours",value:get(current,"value")}], required(current))
send = Button(caption, "primary", Event("followup", {message:"Review coverage",payload:{team:get(current,"key"),hours:get(current,"value")}}), ?required(current,"Choose a team."))
caption = Text("Review selected team")
`;

export const samples = `root = Column([scale, peak, curve, position, detail])
$/draft/a = 2
scale = Slider("Scale factor", 1, 5, $/draft/a, 4)
squares = derive(sequence(-3,3), "squared", "power", {field:"value"}, 2)
points = derive(squares, "y", "multiply", {field:"squared"}, $/draft/a)
peak = Metric("Peak", aggregate(points,"max","y"), "units", {label:"vs unit scale",value:9})
$/draft/x = 0
choice = {field:"value",value:$/draft/x}
curve = Plot("Scaled square", "value", [{kind:"line",field:"y",label:"y"}], points, "number", choice)
position = Slider("Sample x", -3, 3, $/draft/x, 6)
current = lookup(points,choice)
detail = Facts([{label:"x",value:get(current,"value")},{label:"y",value:get(current,"y")}],required(current))
`;

export const signed = `root = Column([position, value, altitude, clear])
$/draft/x = -0.1
$/draft/y = 0
position = Slider("Position", -0.3, 0.3, $/draft/x, steps=6, playback="steps", diagram=line, handle={axis:"x", start:0, end:300, y:30})
line = Diagram("Signed distance from the origin", 300, 60, [{kind:"line", x:0, y:30, x2:300, y2:30},{kind:"label", x:150, y:50, text:"0"}])
value = Metric("Distance", abs($/draft/x))
altitude = Slider("Altitude", -20, 20, $/draft/y, steps=40, diagram=gauge, handle={axis:"y", start:120, end:0, x:120})
gauge = Diagram("Height above or below ground", 240, 120, [{kind:"line", x:120, y:0, x2:120, y2:120}, {kind:"line", x:30, y:60, x2:210, y2:60, dashed:true}])
clear = Button(caption, action=Event("resetDraft"))
caption = Text("Reset both")
`;

export const inspection = `root = Column([find, tabs])
$/draft/q = ""
$/draft/id = "b"
$/data/sites = [{id:"a",name:"East | A",day:1,value:9,internal:"private"},{id:"b",name:"East *B*",day:2,value:null},{id:"c",name:"East C",day:3,value:0},{id:"d",name:"West",day:4,value:6},{id:"private-key",name:null,day:5,value:8}]
find = Search("Site", $/draft/q)
rows = search($/data/sites, $/draft/q)
choice = {field:"id", value:$/draft/id}
tabs = Tabs([{title:"Trend",child:plot},{title:"Records",child:table}])
plot = Plot("Daily observations", "day", [{kind:"line",field:"value",label:"Count"}], rows, axis="number", selection=choice)
table = DataTable("Sites", [{field:"name", label:"Site",kind:"rowHeader"}, {field:"value",label:"Count",kind:"quantity"}], rows, selection=choice)
`;

export const calendar = `root = Column([start, days, results, quote])
$/draft/start = "2028-02-28"
$/draft/days = 2
start = DateTimeInput($/draft/start,true,false,label="Start date")
days = NumberField("Days", $/draft/days, 0, 30)
end = addDays($/draft/start,$/draft/days)
results = Grid([deadline, elapsed, rootValue])
deadline = Metric("Deadline", end)
elapsed = Metric("Elapsed", daysBetween($/draft/start,end), "days")
rootValue = Metric("Square root of days", round(sqrt($/draft/days), 3))
quote = Facts([{label:"Through",value:formatDate(end,"d MMMM yyyy")},{label:"Rental at 600 EUR per day",value:formatCurrency(multiply($/draft/days,600),"EUR")}])
`;
