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
send = Button(caption, "primary", Event("followup", {note: $/draft/note}, userMessage="Review this")${validation ? ', ?areComponentsValid(["note", "threshold", "reviewedSources"], "Check the review.")' : ""})
caption = Text("Send review")
dialog = Dialog("Open captured dialog", portalNote)
portalNote = TextField("Portal note", $/draft/portal${validation ? ', _, "longText", ?length(6, _, "Enter at least six characters about the source review.")' : ""})
reset = Button(resetCaption, "borderless", resetDraft())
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
detail = Facts([{label:"Selected month", value:get(current, "month")}, {label:"Change (records)", value:get(current, "change")}], visible=required(current))
submit = Button(caption, _, Event("followup", {threshold:$/draft/threshold, month:get(current,"month")}, userMessage="Review this month"), _, not(areComponentsValid(["parameter"])), _, ?required(current, "Select a matching month."))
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
detail = Facts([{label:"Release",value:get(selected,"date")},{label:"Median (ms)",value:get(selected,"p50")},{label:"P95 (ms)",value:select(required(p95),p95,"Not measured")}], visible=required(selected))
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
drawing = Diagram("Drag the point on the circle",220,180,[{kind:"circle",x:110,y:90,r:$/draft/r,tone:"accent"},{kind:"circle",x:110,y:90,r:30},{kind:"dimension",x:110,y:90,x2:edge,y2:90,text:"r",stroke:"thin",visible:compare($/draft/r,20,"gte")},{kind:"point",x:110,y:90}])
area = Metric("Area relative to the initial circle",round(power(divide($/draft/r,30),2),2),"×")
reset = Button(caption, action=resetDraft())
caption = Text("Reset radius")
`;

export const bearings = `root = Column([direction, note])
$/draft/angle = 30
direction = Slider("Angle", 0, 90, $/draft/angle, steps=9, playback="steps",diagram=compass, handle={axis:"x",x:25,y:164,scale:2})
x = add(60,multiply(80,cosDeg($/draft/angle)))
y = add(40,multiply(80,sinDeg($/draft/angle)))
compass = Diagram("Clockwise from the east",250,190,[{kind:"polygon",points:[{x:60,y:40},{x:x,y:40},{x:x,y:y}]},{kind:"line",x:60,y:40,x2:155,y2:40,lineStyle:"dashed"},{kind:"angle",x:60,y:40,r:32,start:0,end:$/draft/angle},{kind:"arrow",x:60,y:40,x2:x,y2:y,tone:"accent"},{kind:"callout",x:x,y:y,x2:175,y2:90,text:"Tip"}])
note = Metric("Bearing",round(atan2Deg(subtract(y,40),subtract(x,60)),1),"°")
`;

export const orbit = `root = Column([position,angle])
$/draft/end = 180
position = Slider("Sweep",0,360,$/draft/end,steps=36,playback="motion",diagram=path, handle={axis:"y",x:15,y:10,scale:0.4})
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
reset = Button(caption, action=resetDraft())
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
reset = Button(resetLabel, "borderless", resetDraft())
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
reset = Button(resetLabel, "borderless", resetDraft())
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

export const streamingRows = `root = Column([items,total,reset])
$/draft/items = [{id:"north",name:"North",qty:2,done:false},{id:"west",name:"West",done:false}]
items = List(_template($/draft/items, item))
item = Row([done,name,qty,subtotal,up],align="center")
done = CheckBox("Packed",$done)
name = TextField("Destination",$name,?required($name,"Enter a destination."))
qty = NumberField("Cases",$qty,0,10)
subtotal = Metric("Units",multiply($qty,6))
total = Metric("Total cases",aggregate($/draft/items,"sum","qty"))
up = Button(upLabel,"borderless",move("/draft/items",$id,"up"),disabled=equals(@index(),0))
upLabel = Text("Move up")
reset = Button(resetLabel,_,resetDraft())
resetLabel = Text("Reset")
`;

export const streamingFlow = `root = Column([stages,position])
$/draft/step = 1
stages = Flow("Delivery",[{label:"Dispatch",detail:$/data/dispatch},{label:"Transit",detail:$/data/transit},{label:"Arrive",detail:$/data/arrive}],$/draft/step,playback="steps")
position = Metric("Stage",$/draft/step)
$/data/dispatch = "Package leaves the depot."
$/data/transit = "Package moves to the local hub."
$/data/arrive = "Package reaches its destination."
`;

export const streamingReadings = `root = Column([quantity,total,drawing,series,detail])
$/draft/n = 2
quantity = NumberField("Quantity",$/draft/n,0,10)
total = Metric("Cost",multiply($/draft/n,9),"USD")
drawing = Diagram("Capacity",320,80,[{kind:"circle",x:160,y:40,r:divide($/data/radius,$/draft/n)}])
series = Plot("Value per day","day",[{kind:"line",field:"price",label:"USD"}],$/data/rows)
detail = Text("Only observations with a recorded date are included.")
$/data/radius = 36
$/data/rows = [{day:"Monday",price:10},{day:"Tuesday",price:12}]
`;

export const streamingEdits = `root = Column([seats, cost, note, annual, actions, explanation])
$/draft/seats = 3
seats = NumberField("Seats",$/draft/seats,0,20)
cost = Metric("Monthly",multiply($/draft/seats,12),"USD")
$/draft/note = "Initial"
note = TextField("Note",$/draft/note, _, "shortText", ?required($/draft/note,"Add a note."))
$/draft/annual = true
annual = Switch("Annual billing",$/draft/annual)
actions = Row([reset,send])
send = Button(submitLabel,"primary",Event("followup", {note:$/draft/note,seats:$/draft/seats,annual:$/draft/annual}, userMessage="Review"),?areComponentsValid(["note","seats"],"Check both fields."))
submitLabel = Text("Review")
reset = Button(resetLabel,_,resetDraft())
resetLabel = Text("Reset")
$/draft = {seats:4,annual:true}
explanation = Text("Reset restores the final defaults.")
$/draft = {seats:5,note:"Final",annual:true}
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
reset = Button(clear, _, resetDraft())
clear = Text("Reset")
notice = Banner("Review the team plan.", "warning", _, compare($/draft/seats, 10, "gte"))
details = Disclosure("Before purchasing", tasks, true, $/draft/detail)
tasks = Column([items, count])
items = List(_template($/draft/tasks, task))
task = CheckBox($label, $done)
count = Metric("Completed", aggregate($/draft/tasks, "count", "done"))
submit = Button(send, "primary", Event("followup", {seats:$/draft/seats, annual:$/draft/annual}, userMessage="Review plan"), ?areComponentsValid(["seats", "annual"], "Check the plan."))
send = Text("Review plan")
`;

export const messageOnly = `root = Column([message, review])
$/draft/text = ""
message = TextField("Message",$/draft/text)
review = Button(Text("Review message"),action=Event("followup",userMessage=$/draft/text))
`;

export const registration = `root = Column([count, cost, contact, includeNote, note, actions])
$/draft/count = 2
count = NumberField("Workshop seats",$/draft/count,0,6,?required($/draft/count,"Specify a seat count."))
cost = Metric("Materials",multiply($/draft/count,8),"credits")
$/draft/contact = ""
contact = TextField("Contact name",$/draft/contact,?required($/draft/contact,"Enter your name."))
$/draft/include = false
includeNote = Switch("Add a note",$/draft/include)
$/draft/note = ""
note = TextField("Optional note",$/draft/note,visible=$/draft/include)
actions = ButtonGroup([review,reset],"Registration")
review = Button(Text("Review request"),"primary",Event("followup",{count:$/draft/count,note:select($/draft/include,$/draft/note,"")},userMessage=formatString("Registration for \${/draft/contact}")),?areComponentsValid(["count","contact"],"Check the registration."))
reset = Button(Text("Start over"),action=resetDraft())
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
send = Button(label, "primary", Event("followup", {region:$/draft/region, services:$/draft/services, start:$/draft/start, end:$/draft/end}, userMessage="Review services"), ?areComponentsValid(["region", "services", "startDate", "endDate"],"Check the date range."))
label = Text("Review services")
`;

export const pickup = `root = Column([pickupTime, cutoff, weight, actions])
$/draft/pickup = "2026-06-02T10:30"
$/draft/cutoff = "16:00"
$/draft/weight = ""
pickupTime = DateTimeInput($/draft/pickup, true, true, "2026-06-01T08:00", "2026-06-08T18:00", "Pickup", ?required($/draft/pickup, "Choose a pickup time."))
cutoff = DateTimeInput($/draft/cutoff, false, true, "09:00", "18:00", "Daily cutoff")
weight = TextField("Weight (kg)", $/draft/weight, _, "number")
actions = ButtonGroup([review, reset], "Pickup")
review = Button(label, "primary", Event("followup", {pickup:$/draft/pickup, cutoff:$/draft/cutoff, weight:$/draft/weight}, userMessage="Review pickup"), ?areComponentsValid(["pickupTime", "cutoff", "weight"],"Check pickup details."))
label = Text("Review pickup")
reset = Button(resetLabel, _, resetDraft())
resetLabel = Text("Reset")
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
send = Button(label, "primary", Event("followup", {delivery:$/draft/delivery, city:$/draft/destination, transport:$/draft/methods, extras:$/draft/extras}, userMessage="Review delivery"), ?areComponentsValid(["delivery", "destination", "methods", "extras"],"Check delivery options."))
label = Text("Review delivery")
`;

export const numbers = `root = Column([units, controls, ratio, total, average, zero, exact, submit])
$/draft/units = "12"
$/data/empty = []
units = TextField("Units", $/draft/units, _, "number", ?required($/draft/units, "Enter the unit count."))
controls = ButtonGroup([add, reset], "Edit units")
add = Button(addLabel, _, adjustValue("/draft/units", 1), ?areComponentsValid(["units"], "Enter the unit count."))
addLabel = Text("Add one")
reset = Button(resetLabel, _, resetDraft())
resetLabel = Text("Reset")
ratio = Metric("Cost per unit", divide(120, $/draft/units), "USD")
total = Metric("Twice the count", multiply($/draft/units, 2))
average = Metric("Average of empty list", aggregate($/data/empty, "avg"))
zero = Metric("Count of empty list", aggregate($/data/empty, "count"))
exact = Metric("Larger exact reading", select(compare("9007199254740993", "9007199254740992", "gt"), "9007199254740993", "9007199254740992"))
submit = Button(label, "primary", Event("followup", {units:$/draft/units}, userMessage="Review units"), ?areComponentsValid(["units"], "Check the unit count."))
label = Text("Review units")
`;

/** Notes arrives first so the editor can take focus while Summary is pending. */
export const scopes = `root = Column([settings, submit, items, reset])
$/draft/note = ""
$/draft/lines = [{name:"North", quantity:3}, {name:"South", quantity:7}]
settings = Tabs([{title:"Summary",child:summary}, {title:"Notes",child:note}])
note = TextField("Shared note", $/draft/note, _, "longText", ?required($/draft/note, "Enter a note."))
summary = Text("Add a note on the Notes tab before submitting.")
submit = Button(send, "primary", Event("followup", {note:$/draft/note}, userMessage="Review note"), ?areComponentsValid(["note"], "Check the note."))
send = Text("Send note")
items = List(_template($/draft/lines, line))
line = Row([quantity, review])
quantity = Slider($name, 0, 10, $quantity, 10, ?numeric($quantity, 2, _, "Choose at least two."))
review = Button(region, _, Event("followup", {name:$name, quantity:$quantity}, userMessage="Review quantity"), ?areComponentsValid(["quantity"], "Check the quantity."))
region = Text($name)
reset = Button(clear, _, resetDraft())
clear = Text("Reset")
`;

export const fares = `root = Column([trips, decision, costs],gap="tight")
$/draft/trips = 8
trips = NumberField("Trips this week",$/draft/trips,0,20)
single = multiply(3,$/draft/trips)
saving = subtract(single,18)
result = select(compare(saving,0,"gt"),"The pass costs less.",select(equals(saving,0),"Both cost the same.","Single trips cost less."))
decision = Text(result, visible=required($/draft/trips))
costs = Facts([{label:"Single trips",value:single,unit:"credits"},{label:"Weekly pass",value:18,unit:"credits"},{label:"Savings with the pass",value:saving,unit:"credits"}],layout="rows")
`;

export const decimal = `root = Column([units, decision, readings, clear])
$/draft/units = 3
units = NumberField("Uses today",$/draft/units,0,6)
cost = multiply(0.1,$/draft/units)
difference = subtract(cost,0.3)
conclusion = select(compare(difference,0,"eq"),"Both cost the same.",select(compare(difference,0,"gt"),"The pass costs less.","Pay per use."))
decision = Sentence(["For ",$/draft/units," uses the cost is ",cost," credits. ",conclusion])
readings = Facts([{label:"Compared with 0.3",value:difference},{label:"Remainder",value:mod(cost,0.1)},{label:"Halfway",value:round(1.005,2)},{label:"Total",value:aggregate([{n:0.1},{n:0.2}],"sum","n")}])
clear = Button(resetText,action=resetDraft())
resetText = Text("Reset")
`;

export const journey = `root = Column([trip, position, clear])
$/draft/step = 2
trip = Flow("Delivery",[{label:"Order",detail:"The store receives the order."},{label:"Prepare for dispatch",detail:"The courier checks the label."},{label:"In transit",detail:"The parcel is on its way."},{label:"Delivered",detail:"The recipient has the parcel."}],$/draft/step,playback="steps")
position = Sentence(["Stage ",$/draft/step," of 4."])
clear = Button(resetText,action=resetDraft())
resetText = Text("Reset")
`;

export const trail = `root = Column([degrees, height])
$/draft/angle = 0
$/draft/y = 36
degrees = Slider("Sweep (degrees)",-360,360,$/draft/angle,steps=24,playback="motion",diagram=tracks)
tracks = Diagram("Elliptical trail and direction",260,180,[{kind:"arc",x:130,y:90,r:{x:80,y:$/draft/y},start:0,end:$/draft/angle,tone:"accent",marker:"point"},{kind:"arc",x:130,y:90,r:{x:104,y:add(16,$/draft/y)},start:0,end:$/draft/angle,marker:"arrow",tone:"muted"}])
height = Slider("Vertical radius",20,60,$/draft/y,steps=40)
`;

export const gears = `root = Column([readings, turn],gap="tight")
$/draft/angle = 0
output = multiply(-1.5,$/draft/angle)
readings = Facts([{label:"Input",value:$/draft/angle,unit:"°"},{label:"Output",value:output,unit:"°"},{label:"Ratio",value:"−1.5×"}])
turn = Slider("Input rotation (degrees)",0,360,$/draft/angle,steps=360,playback="motion",diagram=pair)
a = angles(12)
b = angles(8,22.5)
pair = Diagram("12 teeth drive 8 in the opposite direction",270,150,[{kind:"group",translateX:99.5,translateY:75,rotate:$/draft/angle,tone:"accent",shapes:[{kind:"circle",x:0,y:0,r:47},{kind:"repeat",rows:a,rotateField:"value",shapes:[{kind:"rect",x:-6,y:-57,width:12,height:10,fill:"solid",stroke:"none"}]},{kind:"arrow",x:0,y:0,x2:0,y2:-34,stroke:"strong"},{kind:"point",x:0,y:0}]},{kind:"group",translateX:187.5,translateY:75,rotate:output,shapes:[{kind:"circle",x:0,y:0,r:30},{kind:"repeat",rows:b,rotateField:"value",shapes:[{kind:"rect",x:-6,y:-40,width:12,height:10,fill:"solid",stroke:"none"}]},{kind:"arrow",x:0,y:0,x2:0,y2:-22,stroke:"strong"},{kind:"point",x:0,y:0}]}])
`;

export const stations = `root = Column([map, details])
$/data/stations = [{id:"A",name:"Hilltop",x:52,y:68,size:1},{id:"B",name:"Midtown",x:162,y:94,size:1.2},{id:"C",name:"Harbor",x:270,y:44,size:0.85}]
$/draft/place = "A"
map = Diagram("Choose a stop",320,140,[{kind:"curve",x:67,y:54.4,x2:144,y2:77.7,control:{x:96,y:15},tone:"muted",lineStyle:"dotted"},{kind:"curve",x:186,y:106.2,x2:253,y2:35.3,control:{x:211,y:120},control2:{x:222,y:18},lineStyle:"dashed"},{kind:"repeat",rows:$/data/stations,xField:"x",yField:"y",scaleField:"size",keyField:"id",labelField:"name",shapes:[{kind:"ellipse",x:0,y:0,rx:25,ry:17},{kind:"label",x:0,y:0,textField:"id"}]},{kind:"label",x:2,y:18,text:"West"},{kind:"callout",x:289,y:42,x2:316,y2:18,text:"East"}],selection={value:$/draft/place})
selected = lookup($/data/stations,{field:"id",value:$/draft/place})
details = Facts([{label:"Station",value:get(selected,"name")},{label:"Code",value:get(selected,"id")}],visible=required(selected))
`;

export const sweep = `root = Column([amount, share, caption])
$/draft/degrees = 90
amount = Slider("Sweep (degrees)",-360,360,$/draft/degrees,steps=24,playback="steps",diagram=sector)
sector = Diagram("Clockwise from the top",240,160,[{kind:"circle",x:120,y:80,r:60,tone:"muted",fill:"none",stroke:"thin"},{kind:"sector",x:120,y:80,r:60,start:-90,end:subtract($/draft/degrees,90),tone:"accent"},{kind:"group",originX:120,originY:80,rotate:$/draft/degrees,shapes:[{kind:"arrow",x:120,y:80,x2:120,y2:20,stroke:"strong"}]}])
share = Meter("Fraction of a turn",abs($/draft/degrees),360)
caption = Text(formatString("Signed rotation: \${/draft/degrees}°"),variant="caption")
`;

export const binary = `root = Column([step, reason, progress])
$/draft/step = 1
step = Slider("Search step",1,3,$/draft/step,steps=2,playback="steps",diagram=search)
first = equals($/draft/step,1)
second = equals($/draft/step,2)
at = select(first,140,select(second,220,180))
items = derive(sequence(1,13,2),"x","multiply",{field:"value"},20)
search = Diagram("Binary search for 9",280,82,[{kind:"group",translateX:at,tone:"accent",shapes:[{kind:"rect",x:-17,y:30,width:34,height:32,stroke:"strong"},{kind:"arrow",x:0,y:5,x2:0,y2:24},{kind:"line",x:-12,y:71,x2:12,y2:71,tone:"success",stroke:"strong",visible:equals($/draft/step,3)}]},{kind:"repeat",rows:items,xField:"x",shapes:[{kind:"rect",x:-17,y:30,width:34,height:32,stroke:"thin",tone:"muted",fill:"none"},{kind:"label",x:0,y:46,textField:"value"}]}])
reason = Text(select(first,"7 is too small. Keep the right half.",select(second,"11 is too large. Check the remaining value on its left.","Found 9 at index 4.")))
progress = ProgressIndicator("Comparisons",$/draft/step,3)
`;

export const expansion = `root = Column([count, drawing])
$/draft/n = 5000
count = NumberField("Sample count",$/draft/n,1,5000)
drawing = Diagram("Repeated triangles",220,72,[{kind:"repeat",rows:sequence(1,$/draft/n),xField:"value",shapes:[{kind:"polygon",points:[{x:12,y:12},{x:15,y:60},{x:18,y:12}]}]}])
`;

export const GENUI_REPORT = [
  "## Plugin delivery review",
  "The package contents and component activation were verified.",
  "```a2ui render",
  review(false, "Captured delivery review") + "```",
  "You can send a note above or reply in the chat.",
  "The animation is independent of the review.",
  "```a2ui render",
  gears + "```",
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
detail = Facts([{label:"Plan",value:get(current,"plan")},{label:"Hourly rate (USD)",value:get(current,"rate")}], visible=required(current))
reset = Button(caption,"borderless",resetDraft())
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
detail = Facts([{label:"Team",value:get(current,"key")},{label:"Hours",value:get(current,"value")}], visible=required(current))
send = Button(caption, "primary", Event("followup", {team:get(current,"key"),hours:get(current,"value")}, userMessage="Review coverage"), ?required(current,"Choose a team."))
caption = Text("Review selected team")
`;

export const coverage = `root = Column([query, summary, chart, reset])
$/draft/query = ""
query = Search("Filter by station name",$/draft/query)
$/data/meters = [["East",0,"West"],["South",null,"East"],["West",7,"Center"],["Northeast",11,"Hill"]]
meters = records($/data/meters,["station","value","zone"])
visibleRows = search(meters,$/draft/query,["station"])
summary = Facts([{label:"Reporting",value:aggregate(visibleRows,"observed","value")},{label:"Stations",value:aggregate(visibleRows,"count")},{label:"Measured",value:aggregate(visibleRows,"sum","value"),unit:"kWh"}])
chart = Plot("Electricity by station","station",[{kind:"bar",field:"value",label:"Energy (kWh)"}],visibleRows,xLabel="Station",tableLabel="Meter readings")
reset = Button(Text("Reset"),action=resetDraft())
`;

export const reference = `root = Column([time, total, chart])
$/draft/rate = 2
time = Slider("Speed (m/s)",1,5,$/draft/rate,steps=4)
total = Metric("Distance in 3 s",multiply(3,$/draft/rate),"m")
rows = derive(sequence(0,10),"meters","multiply",{field:"value"},$/draft/rate)
chart = Plot("Distance over time","value",[{kind:"line",field:"meters",label:"Distance (m)"}],rows,axis="number",referenceX=3,xLabel="Time (s)",tableLabel="Measurements")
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
detail = Facts([{label:"x",value:get(current,"value")},{label:"y",value:get(current,"y")}], visible=required(current))
`;

export const signed = `root = Column([position, value, altitude, clear])
$/draft/x = -0.1
$/draft/y = 0
position = Slider("Position", -0.3, 0.3, $/draft/x, steps=6, playback="steps", diagram=line, handle={axis:"x", start:0, end:300, y:30})
line = Diagram("Signed distance from the origin", 300, 60, [{kind:"line", x:0, y:30, x2:300, y2:30},{kind:"label", x:150, y:50, text:"0"}])
value = Metric("Distance", abs($/draft/x))
altitude = Slider("Altitude", -20, 20, $/draft/y, steps=40, diagram=gauge, handle={axis:"y", start:120, end:0, x:120})
gauge = Diagram("Height above or below ground", 240, 120, [{kind:"line", x:120, y:0, x2:120, y2:120}, {kind:"line", x:30, y:60, x2:210, y2:60, lineStyle:"dashed"}])
clear = Button(caption, action=resetDraft())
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
