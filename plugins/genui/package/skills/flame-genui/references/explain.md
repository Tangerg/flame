# Illustrate a relationship

Use Diagram when changing a parameter or selecting an object clarifies the
answer. For static flows use Markdown Mermaid. Give a useful caption and a
text description of the relationship. Use a fixed logical width and height.
The origin is at top left. Positive y points down. Leave room for labels.
Coordinates, dimensions, text and emphasis accept bindings or functions.
A Slider includes exact entry. A selectable Diagram supports keyboard use.
Avoid preset buttons or a second selector unless explicitly requested.

```a2ui render
root = Column([radius, area])
$/draft/r = 40
radius = Slider("Radius", 5, 70, $/draft/r, steps=65, diagram=drawing, handle={axis:"radius",x:100,y:80})
edge = add(100, $/draft/r)
drawing = Diagram("Radius from the center to the rim", 200, 160, [{kind:"circle",x:100,y:80,r:$/draft/r,tone:"accent"},{kind:"line",x:100,y:80,x2:edge,y2:80},{kind:"point",x:100,y:80},{kind:"label",x:100,y:64,text:"r"}])
area = Metric("Area", round(multiply(3.141593,multiply($/draft/r,$/draft/r)),2), "units²")
```

Use `diagram=drawing` to put a Diagram inside a Slider. Include only the
Slider in the layout. Add `handle={axis:"x",x:10,y:50}` for direct dragging.
The handle starts at x,y plus value times optional scale
(default 1) along axis "x", "y" or "radius" (distance from x,y, drawn
rightward). Keep the entire range in bounds. For automatic progression
add `playback="motion"` or slow `playback="steps"` and a steps count.
Includes play, pause, previous, next and restart. No extra buttons needed.

- Use a literal array of shapes. Point, circle, label and rect start at
  `x,y`. A rect uses top left, `width,height`. A circle uses center and `r`.
  Label text is plain. Optional `align` is start, middle or end.
- Line and arrow go from `x,y` to `x2,y2`. An arc uses center `x,y`, radius
  `r`, and `start,end` in clockwise degrees from right, at most one turn.
  Use dashed:true on line or arrow. Dimension and callout use the same
  endpoints plus text. Angle takes arc fields and labels its degrees.
  Polyline uses `points:[{x:10,y:20},{x:30,y:40}]`. Polygon closes 3+ points.
  Use lowercase kinds.
- Optional `tone` is default, accent, success, warning or danger. Inside
  each shape use a colon for every field including `emphasis`. For direct
  selection give each target a unique string `key` and an accessible
  `label`. Omit keys on decorations.
  Keep coordinates in the logical canvas at every slider position.

```a2ui render
root = Column([flow, note])
$/draft/node = "api"
flow = Diagram("Choose a request stage", 320, 86, [{kind:"rect",x:8,y:16,width:112,height:54,key:"api",label:"API"},{kind:"label",x:64,y:43,text:"API"},{kind:"arrow",x:126,y:43,x2:194,y2:43},{kind:"rect",x:200,y:16,width:112,height:54,key:"db",label:"Storage"},{kind:"label",x:256,y:43,text:"Storage"}], selection={value:$/draft/node})
note = Text(select(equals($/draft/node,"db"),"Storage reads the record.","The API checks the request."), visible=required($/draft/node))
```

Use sinDeg and cosDeg for degrees, atan2Deg(y,x) for direction, mod(a,b)
with a positive divisor and lerp(a,b,t) for t from 0 to 1. Label approximate
simulations. For a sampled trace use integer sequence and name each derive.
Use one row operand for abs, sqrt, sinDeg or cosDeg and two for arithmetic.

```a2ui render
root = Slider("Angle (degrees)", 10, 360, $/draft/end, steps=35, playback="motion", diagram=orbit)
$/draft/end = 90
samples = sequence(0,$/draft/end,10)
cosines = derive(samples,"c","cosDeg",{field:"value"})
sines = derive(cosines,"s","sinDeg",{field:"value"})
dx = derive(sines,"dx","multiply",{field:"c"},80)
dy = derive(dx,"dy","multiply",{field:"s"},50)
xs = derive(dy,"x","add",{field:"dx"},100)
path = derive(xs,"y","add",{field:"dy"},70)
orbit = Diagram("Clockwise ellipse",200,140,[{kind:"trace",rows:path,xField:"x",yField:"y",tone:"accent"}])
```

For steps, use a single draft position. Let the Slider run the sequence.
Bind emphasis and the explanation to that position. For custom actions
use a ButtonGroup instead of duplicating the playback controls.
Pass writes directly to buttons with an initialized, quoted draft path.
Use `setValue("/draft/step",1)` for direct selection and `toggleValue`
for a boolean. Icon names include "add", "check", "close", "arrowBack",
"arrowForward" and "refresh". Give standalone icons a label.

```a2ui render
root = Column([stage, explanation])
$/draft/step = 1
stage = Slider("Request stage", 1, 3, $/draft/step, steps=2, playback="steps", diagram=flow)
sent = equals($/draft/step,1)
reading = equals($/draft/step,2)
flow = Diagram("Request path",300,60,[{kind:"rect",x:5,y:10,width:80,height:40,emphasis:sent},{kind:"label",x:45,y:30,text:"Send"},{kind:"rect",x:110,y:10,width:80,height:40,emphasis:reading},{kind:"label",x:150,y:30,text:"Read"},{kind:"rect",x:215,y:10,width:80,height:40,emphasis:equals($/draft/step,3)},{kind:"label",x:255,y:30,text:"Reply"}])
explanation = Text(select(sent,"The client sends a request.",select(reading,"The service reads storage.","The client receives the result.")))
```

## Additional signatures

• power(a, b)
• sqrt(value)
• clamp(value, min?, max?)
• abs(value)
• min(a, b)
• max(a, b)
• mod(a, b)
• lerp(a, b, t)
• Diagram(label, width (static), height (static), shapes (static), selection? (static), visible?)
• sinDeg(value)
• cosDeg(value)
• atan2Deg(a, b)
• sequence(start, end, step?)
• derive(items, name, op, a, b?)  op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"sqrt"|"sinDeg"|"cosDeg"
• ButtonGroup(children, label, visible?)
• Tabs(tabs (static), weight? (static), visible?)
• Divider(axis? (static), weight? (static), visible?)  axis="horizontal"|"vertical"
• Icon(name (static), label?, visible?)  name="add"|"arrowBack"|"arrowForward"|"calendarToday"|"check"|"close"|"delete"|"edit"|"favorite"|"home"|"refresh"|"search"|"star"
• Badge(text, tone? (static), visible?)  tone="default"|"accent"|"success"|"warning"|"danger"
• setValue(path, value)
• toggleValue(path)
• adjustValue(path, delta, min?, max?)
• not(value)
