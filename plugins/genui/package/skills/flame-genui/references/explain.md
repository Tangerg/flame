# Illustrate a relationship

Show one relationship per drawing. Use a quiet reference and one focal
mark. End connectors at node edges. Put long text outside the drawing.
Keep the first and last states readable when paused and at narrow widths.
Animate only changes that explain the answer. Use slow steps for discrete
events.

Use fixed dimensions and short labels. The origin is top left. Leave
room around the edges. Units are logical, including distances on a drag
track. Use a Slider and a readout alone for a changing number.

A Slider can own a `diagram`. Add `handle` only to drag directly on it.
Include only the Slider in the layout. Put the initial value in the
draft. Slider takes min and max in the displayed units. Bind the value directly
so the exact input agrees with the drawing. Map min and max to start and
end in the diagram, even across zero. For an upward axis use
`axis:"y", x:40, start:160, end:20`.

```a2ui render
root = Column([offset, distance])
$/draft/x = -0.5
offset = Slider("Position",-2.5,2.5,$/draft/x,steps=10,diagram=axis,handle={axis:"x",start:20,end:300,y:28})
axis = Diagram("Position relative to zero",320,66,[{kind:"line",x:20,y:28,x2:300,y2:28},{kind:"label",x:160,y:52,text:"0"}])
distance = Metric("Distance",abs($/draft/x))
```

For a radius use the center x,y. The handle follows distance, drawn to
the right. For direct offsets use x,y plus value times positive scale
(default 1) along x or y. Keep both ends inside the canvas.

```a2ui render
root = Column([radius, area])
$/draft/r = 40
radius = Slider("Radius", 5, 70, $/draft/r, steps=65, diagram=drawing, handle={axis:"radius",x:100,y:80})
edge = add(100, $/draft/r)
drawing = Diagram("Radius from the center to the rim", 200, 160, [{kind:"circle",x:100,y:80,r:$/draft/r,tone:"accent"},{kind:"line",x:100,y:80,x2:edge,y2:80},{kind:"point",x:100,y:80},{kind:"label",x:100,y:64,text:"r"}])
area = Metric("Area", round(multiply(3.141593,multiply($/draft/r,$/draft/r)),2), "units²")
```

## Draw with marks

Use lowercase kinds in a literal array. Bind coordinates and text.
To highlight a step use `emphasis:equals($/draft/n,2)` and a caption.
To reveal a mark or a group only at that step use `visible:equals($/draft/n,2)`.
Keep `tone`, `stroke`, `lineStyle` and `fill` literal. Never bind or call
`select` on them. Keep the entire drawing in bounds at every stop.

- Point, circle, ellipse and label are centered at `x,y`. A circle uses
  `r`, an ellipse uses `rx,ry`. A rect starts at top left with `width,height`.
  Label uses plain `text` and optional `align` of start, middle or end.
- Line and arrow go from `x,y` to `x2,y2`. Curve adds `control:{x:40,y:10}`
  and optionally `control2` for a cubic. Dimension and callout use the
  same endpoints plus text. Polyline takes `points:[{x:10,y:20},{x:30,y:40}]`.
  Polygon closes three or more points.
- Arc, sector and angle use center `x,y`, radius `r` and `start,end` in
  clockwise degrees from right, up to one turn. Angle labels the sweep.
  Sector fills it. Use actual zero for an empty sweep.
- Tones are default, muted, accent, success, warning and danger.
  Lines and contours accept `stroke` (thin, normal, strong) and
  `lineStyle` (solid, dashed, dotted). Closed areas take `fill` (none,
  soft, solid) and may omit their stroke with `stroke:"none"`.
- Use `key` only for selection. With `selection` on Diagram, give each
  target a unique string key and accessible label. Omit keys elsewhere.

```a2ui render
root = Column([flow, note])
$/draft/node = "api"
flow = Diagram("Choose a request stage", 320, 86, [{kind:"rect",x:8,y:16,width:112,height:54,key:"api",label:"API"},{kind:"label",x:64,y:43,text:"API"},{kind:"arrow",x:126,y:43,x2:194,y2:43},{kind:"rect",x:200,y:16,width:112,height:54,key:"db",label:"Storage"},{kind:"label",x:256,y:43,text:"Storage"}], selection={value:$/draft/node})
note = Text(select(equals($/draft/node,"db"),"Storage reads the record.","The API checks the request."), visible=required($/draft/node))
```

## Move a whole object

Group holds `shapes`. Scale by a positive factor, rotate in degrees about
`originX,originY` (default 0,0), then add `translateX,translateY`. Use local
coordinates around zero. Keep upright captions outside a rotating group.

Repeat takes `rows` and a fixed `shapes` array. Map at least one
field with `xField,yField,rotateField,scaleField`. These set translation,
clockwise rotation and positive scale at the local origin. Keep local
coordinates explicit, even for `{kind:"point",x:0,y:0}`. Use group
around repeat for a moving wheel. Keep groups at the top level. Never
repeat groups, traces or other repeats. Avoid duplicate end samples.
For eight spokes offset half a step use `sequence(22.5,337.5,45)`.

```a2ui render
root = Column([turn, note],gap="tight")
$/draft/minute = 0
turn = Slider("Minutes",0,60,$/draft/minute,steps=60,playback="motion",diagram=clock)
ticks = sequence(0,330,30)
angle = multiply(6,$/draft/minute)
clock = Diagram("One revolution per hour",240,180,[{kind:"group",translateX:120,translateY:90,shapes:[{kind:"circle",x:0,y:0,r:77,fill:"none",tone:"muted"},{kind:"repeat",rows:ticks,rotateField:"value",shapes:[{kind:"line",x:0,y:-75,x2:0,y2:-66}]}]},{kind:"group",translateX:120,translateY:90,rotate:angle,tone:"accent",shapes:[{kind:"arrow",x:0,y:6,x2:0,y2:-58,stroke:"strong"},{kind:"point",x:0,y:0}]}])
note = Facts([{label:"Elapsed",value:$/draft/minute,unit:"min"},{label:"Rotation",value:angle,unit:"°"}])
```

For distinct selectable instances add `keyField` and `labelField` together.
Use unique text keys across the drawing. Bind selection once to Diagram.
Inside the template, label may take a scalar `textField` instead of text.

```a2ui render
root = Column([sites, info])
$/data/sites = [{id:"a",name:"North",x:45,y:40},{id:"b",name:"South",x:205,y:65}]
$/draft/id = "a"
sites = Diagram("Choose a station",250,105,[{kind:"curve",x:65.8,y:31,x2:188,y2:52,control:{x:130,y:5},lineStyle:"dashed"},{kind:"repeat",rows:$/data/sites,xField:"x",yField:"y",keyField:"id",labelField:"name",shapes:[{kind:"ellipse",x:0,y:0,rx:24,ry:18},{kind:"label",x:0,y:0,textField:"id"}]}],selection={value:$/draft/id})
item = lookup($/data/sites,{field:"id",value:$/draft/id})
info = Facts([{label:"Station",value:get(item,"name")}],visible=required(item))
```

## Paths and playback

Use sinDeg and cosDeg for degrees. For signed direction use
`Metric("Angle",atan2Deg($/draft/y,$/draft/x),"°")`. It is unavailable
at the origin. To draw positive y upward, use `subtract(centerY,dy)`.
Use mod with a positive divisor and lerp(a,b,t) for t from 0 to 1.

For a growing trace, sequence gives one numeric value per row, including
the end when reachable. Derive each coordinate separately. A trace with
one sample shows the starting point. Never fake a small nonzero sweep.

```a2ui render
root = Slider("Sweep",0,360,$/draft/end,steps=36,playback="motion",diagram=path)
$/draft/end = 90
samples = sequence(0,$/draft/end,10)
cosines = derive(samples,"c","cosDeg",{field:"value"})
sines = derive(cosines,"s","sinDeg",{field:"value"})
dx = derive(sines,"dx","multiply",{field:"c"},90)
dy = derive(dx,"dy","multiply",{field:"s"},50)
xs = derive(dy,"x","add",{field:"dx"},110)
rows = derive(xs,"y","add",{field:"dy"},70)
path = Diagram("Elliptical arc",220,140,[{kind:"trace",rows:rows,xField:"x",yField:"y",tone:"accent"}])
```

For playback use one draft step. Bind emphasis and the explanation to
that step. Slider displays its diagram once and includes pause, back,
next and restart. Omit duplicate diagrams and control instructions.
Only for extra actions, give Button a direct write such as
`setValue("/draft/step",1)` or `toggleValue("/draft/on")`.
Give standalone icons a label.

```a2ui render
root = Column([stage, explanation])
$/draft/step = 1
stage = Slider("Request stage", 1, 3, $/draft/step, steps=2, playback="steps", diagram=flow)
sent = equals($/draft/step,1)
reading = equals($/draft/step,2)
flow = Diagram("Request path",300,60,[{kind:"rect",x:5,y:10,width:80,height:40,tone:"accent",emphasis:sent},{kind:"label",x:45,y:30,text:"Send"},{kind:"arrow",x:85,y:30,x2:110,y2:30,visible:compare($/draft/step,1,"gt")},{kind:"rect",x:110,y:10,width:80,height:40,tone:"warning",emphasis:reading},{kind:"label",x:150,y:30,text:"Read"},{kind:"arrow",x:190,y:30,x2:215,y2:30,visible:equals($/draft/step,3)},{kind:"rect",x:215,y:10,width:80,height:40,tone:"success",emphasis:equals($/draft/step,3)},{kind:"label",x:255,y:30,text:"Reply"}])
explanation = Text(select(sent,"The client sends a request.",select(reading,"The service reads storage.","The client receives the result.")))
```

## Additional signatures

• power(a, b)
• sqrt(value)
• mod(a, b)
• Diagram(label, width*, height*, shapes*, selection?*, visible?)
• lookup(items, selection)
• get(record, field)
• sinDeg(value)
• cosDeg(value)
• atan2Deg(a, b)
• sequence(start, end, step?)
• derive(items, name, op, a, b?)  op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"sqrt"|"sinDeg"|"cosDeg"
• ButtonGroup(children, label, visible?)
• Divider(axis?*, weight?*, visible?)  axis="horizontal"|"vertical"
• Icon(name*, label?, visible?)  name="add"|"arrowBack"|"arrowForward"|"calendarToday"|"check"|"close"|"delete"|"edit"|"favorite"|"home"|"refresh"|"search"|"star"
• Badge(text, tone?*, visible?)  tone="default"|"accent"|"success"|"warning"|"danger"
• setValue(path, value)
• toggleValue(path)
• adjustValue(path, delta, min?, max?)
• not(value)
