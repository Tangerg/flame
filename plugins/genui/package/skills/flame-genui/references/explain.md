# Illustrate a relationship

For changing quantities, a Slider with playback and a Metric or
ProgressIndicator often suffice. For a drawing, use fixed dimensions
and short labels. The origin is top left. Leave room around the edges.

Put both `diagram` and `handle` on Slider. Add only the Slider to the
layout. Put the initial value in the draft. The first two numbers in
Slider are min and max in the displayed units. Bind that number directly
so the exact input agrees with the drawing. Map min and max to start and
end in pixels, even across zero. For an upward axis use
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

Coordinates, text and emphasis can change with a binding.

- Use a literal array of shapes. Point, circle, label and rect start at
  `x,y`. A rect uses top left, `width,height`. A circle uses center and `r`.
  Label text is plain. Optional `align` is start, middle or end.
- Line and arrow go from `x,y` to `x2,y2`. An arc uses center `x,y`, radius
  `r`, and `start,end` in clockwise degrees from right, at most one turn.
  Use dashed:true on line or arrow. Dimension and callout use the same
  endpoints plus text. Angle takes arc fields and labels its degrees.
  Polyline uses `points:[{x:10,y:20},{x:30,y:40}]`. Polygon closes 3+ points.
  Use lowercase kinds.
- Optional `tone` is a fixed literal (default, accent, success, warning
  or danger). For a changing highlight use `emphasis:equals($/draft/n,2)`.
  Use a colon for every field in a shape. For direct
  selection give each target a unique string `key` and an accessible
  `label`. Omit keys on decorations.
  Keep coordinates in the logical canvas at every slider position.

```a2ui render
root = Column([flow, note])
$/draft/node = "api"
flow = Diagram("Choose a request stage", 320, 86, [{kind:"rect",x:8,y:16,width:112,height:54,key:"api",label:"API"},{kind:"label",x:64,y:43,text:"API"},{kind:"arrow",x:126,y:43,x2:194,y2:43},{kind:"rect",x:200,y:16,width:112,height:54,key:"db",label:"Storage"},{kind:"label",x:256,y:43,text:"Storage"}], selection={value:$/draft/node})
note = Text(select(equals($/draft/node,"db"),"Storage reads the record.","The API checks the request."), visible=required($/draft/node))
```

Use sinDeg and cosDeg for degrees. For signed direction use
`Metric("Angle",atan2Deg($/draft/y,$/draft/x),"°")`. It is unavailable
at the origin. To draw positive y upward, use `subtract(centerY,dy)`.
Use mod with a positive divisor and lerp(a,b,t) for t from 0 to 1.

For a growing trace, sequence gives one integer value per row, including
the end when reachable. Derive each coordinate separately. Supply at
least two points. Use a moving point for a single position.

```a2ui render
root = Slider("Sweep",10,360,$/draft/end,steps=35,playback="motion",diagram=path)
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

For a sequence use one draft step. Bind emphasis and the explanation to
that step. Playback already includes pause, back, next and restart.
Only for extra actions, give Button a direct write such as
`setValue("/draft/step",1)` or `toggleValue("/draft/on")`.
Give standalone icons a label.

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
• mod(a, b)
• Diagram(label, width*, height*, shapes*, selection?*, visible?)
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
