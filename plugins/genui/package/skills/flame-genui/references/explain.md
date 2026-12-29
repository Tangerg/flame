# Illustrate a relationship

Use Flow for an ordered path. Draw custom geometry only for a spatial
relationship. Use a quiet reference and one focal mark. End connectors
at node edges. Put long text outside the drawing.
Keep the first and last states readable when paused and at narrow widths.
Animate only changes that explain the answer. Use slow steps for discrete
events.

Use Flow for a selectable path as shown in the core. For spatial
relationships use Diagram with fixed dimensions and
a top-left origin. Leave room around the edges. Units are logical,
including distances on a drag track. Express computes the geometry
locally. Use `angles` and repeat directly, without scripts or shell.

A Slider can own a `diagram`. Add `handle` only to drag directly on it.
For an integrated figure put the live reading above the Slider in the
layout. Declare the control early. Refer to the drawing by name and
define it last. Never repeat it in the layout.
Slider takes min and max in the displayed units. Bind the value directly
so the exact input agrees with the drawing. Map min and max to start and
end in the diagram, even across zero. For an upward axis use
`axis:"y", x:40, start:160, end:20`.

```a2ui render
root = Column([distance, offset])
$/draft/x = -0.5
distance = Metric("Distance",abs($/draft/x))
offset = Slider("Position",-2.5,2.5,$/draft/x,steps=10,diagram=axis,handle={axis:"x",start:20,end:300,y:28})
axis = Diagram("Position relative to zero",320,66,[{kind:"line",x:20,y:28,x2:300,y2:28},{kind:"label",x:160,y:52,text:"0"}])
```

For a radius use the center x,y. The handle follows distance, drawn to
the right. For direct offsets use x,y plus value times positive scale
(default 1) along x or y. Keep both ends inside the canvas.

```a2ui render
root = Column([area, radius])
$/draft/r = 40
area = Metric("Area", round(multiply(3.141593,multiply($/draft/r,$/draft/r)),2), "units²")
radius = Slider("Radius", 5, 70, $/draft/r, steps=65, diagram=drawing, handle={axis:"radius",x:100,y:80})
edge = add(100, $/draft/r)
drawing = Diagram("Radius from the center to the rim", 200, 160, [{kind:"circle",x:100,y:80,r:$/draft/r,tone:"accent"},{kind:"line",x:100,y:80,x2:edge,y2:80},{kind:"point",x:100,y:80},{kind:"label",x:100,y:64,text:"r"}])
```

## Draw with marks

Use lowercase kinds in a literal array. Bind coordinates and text.
To highlight a step use `emphasis:equals($/draft/n,2)` and a caption.
To reveal a group from that step use `visible:compare($/draft/n,2,"gte")`.
Keep `tone`, `stroke`, `lineStyle` and `fill` literal. Never bind or call
`select` on them. Keep the entire drawing in bounds at every stop.

Choose the kind from the shape fields below.

- Center points, circles, ellipses and labels at `x,y`. Use a circle for
  a dot with a radius or fill. Rectangles start at the top left.
  Omit `align` on labels for automatic centering and edge alignment.
  To force a centered label use `align:"middle"`.
- Draw from `x,y` to `x2,y2`. Use `control:{x:40,y:10}` on a curve and
  add `control2` for a cubic. Supply points as `[{x:10,y:20},{x:30,y:40}]`.
  A polygon closes three or more points.
- Sweep from `start` to `end` in clockwise degrees from the right, up
  to one turn. Decrease angles to go counterclockwise. An angle labels
  the sweep. An arc draws the path and a sector fills it. Only arcs and
  sectors take an elliptical radius `r:{x:90,y:50}` or an endpoint
  `marker:"point"` or `marker:"arrow"`. At zero only the point remains.
- Use `tone:"muted"` on guides. Use `lineStyle` to distinguish a
  projection from the actual path. Use `fill` only for closed areas.
- Use `key` only for selection. With `selection` on Diagram, give each
  target a unique string key and accessible label. Omit keys elsewhere.

## Move a whole object

Use groups only at the top level. Inside a group put marks, traces
and repeats side by side. Never nest groups. To highlight a single
mark set its own tone. Scale a group by a positive factor, rotate in
degrees about `originX,originY` (default 0,0), then add
`translateX,translateY`. Use local coordinates around zero. Keep
upright captions outside a rotating group.

To repeat a primitive for each record, map a field with
`xField,yField,rotateField,scaleField` for translation, clockwise
rotation or positive scale. Give local coordinates even at 0,0.
Apply tone, emphasis and stroke to the marks inside `shapes`. Repeat
itself takes no appearance options. Never repeat groups, traces or
repeats.

For dials, blades or teeth draw one mark in local coordinates and
rotate the whole group with a single angle. Repeat the mark using
`rotateField:"value"` and `angles(count,offset)`. This yields one turn
in degrees without repeating the endpoint. Offset defaults to zero.
For a distinct first spoke draw it at zero in the same group and repeat
the rest with `rows:slice(angles(7),1)`.

For two meshing wheels put the input and signed output first. Adapt
the following layout. For tooth counts A and B use pitch radii 5A and
5B. Separate centers by their sum. Use the same tooth size on both,
centered at the pitch radius. A tooth on the right meets a gap on the
left. Offset an even driven count by half a pitch in its repeat alone.
Keep this offset out of the output angle. Rotation needs no trigonometry.

```a2ui render
root = Column([readings, turn])
$/draft/angle = 0
output = divide(multiply(-8,$/draft/angle),12)
readings = Facts([{label:"8 teeth",value:$/draft/angle,unit:"°"},{label:"12 teeth",value:output,unit:"°"}])
turn = Slider("Input (°)",0,360,$/draft/angle,steps=360,playback="motion",diagram=pair)
driver = angles(8)
driven = angles(12,15)
pair = Diagram("Eight teeth drive twelve in reverse",240,150,[
  {kind:"group",translateX:60,translateY:75,rotate:$/draft/angle,tone:"accent",shapes:[
    {kind:"repeat",rows:driver,rotateField:"value",shapes:[{kind:"rect",x:35,y:-7,width:10,height:14,fill:"solid"}]},
    {kind:"circle",x:0,y:0,r:36,fill:"soft"},{kind:"line",x:0,y:0,x2:0,y2:-31}]},
  {kind:"group",translateX:160,translateY:75,rotate:output,tone:"warning",shapes:[
    {kind:"repeat",rows:driven,rotateField:"value",shapes:[{kind:"rect",x:55,y:-7,width:10,height:14,fill:"solid"}]},
    {kind:"circle",x:0,y:0,r:56,fill:"soft"},{kind:"line",x:0,y:0,x2:0,y2:-51}]}])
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

For a clockwise dial from the top use `start:-90,end:subtract($/draft/sweep,90)`.
Keep the full turn at 360. For multiple revolutions, rotate the group by
the actual angle and use a separate readout for the total.

```a2ui render
root = Slider("Sweep (°)",0,360,$/draft/end,steps=36,playback="motion",diagram=path)
$/draft/end = 0
path = Diagram("Elliptical arc",220,140,[{kind:"arc",x:110,y:70,r:{x:90,y:50},start:0,end:$/draft/end,marker:"point",tone:"accent"}])
```

For a sampled path use trace. Sequence gives one value per row including
the end when reachable. Derive one coordinate at a time. One sample
shows only the starting point. Supply both coordinates at every step.

```a2ui render
root = Slider("Distance",0,10,$/draft/end,steps=10,diagram=path)
$/draft/end = 5
points = sequence(0,$/draft/end)
dx = derive(points,"dx","multiply",{field:"value"},20)
xs = derive(dx,"x","add",{field:"dx"},10)
square = derive(xs,"square","power",{field:"value"},2)
rows = derive(square,"y","add",{field:"square"},10)
path = Diagram("Quadratic path",220,120,[{kind:"trace",rows:rows,xField:"x",yField:"y",tone:"accent"}])
```

Use one draft step for playback, caption and choice. Use `diagram=`
only with a Diagram. Never render it twice. For long step details, write
the control first and supply the initial step's description next.

```a2ui render
root = Flow("Request",[{label:"Send",detail:$/data/start},{label:"Read",detail:$/data/read},{label:"Reply",detail:$/data/reply}],$/draft/step,playback="steps")
$/draft/step = 1
$/data/start = "The client sends a request."
$/data/read = "The service reads storage."
$/data/reply = "The client receives the result."
```

Only for extra actions give Button a direct write such as
`setValue("/draft/step",1)` or `toggleValue("/draft/on")`.
Give standalone icons a label.

## Additional signatures

Divider(axis?*,weight?*,visible?) axis="horizontal"|"vertical"
Diagram(label,width*,height*,shapes*,selection?*,visible?)
Icon(name*,label?,visible?) name="add"|"arrowBack"|"arrowForward"|"calendarToday"|"check"|"close"|"delete"|"edit"|"favorite"|"home"|"refresh"|"search"|"star"
Badge(text,tone?*,visible?) tone="default"|"accent"|"success"|"warning"|"danger"
ButtonGroup(children,label,visible?) children=Button
not(value)
power(a,b)
atan2Deg(a,b)
sqrt(value)
sinDeg(value)
cosDeg(value)
derive(items,name,op,a,b?) op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"floor"|"ceil"|"sqrt"|"sinDeg"|"cosDeg"
slice(items,start,end?)
angles(count,offset?)
sequence(start,end,step?)
lookup(items,selection)
get(record,field)
setValue(path,value) action
toggleValue(path) action
adjustValue(path,delta,min?,max?) action

## Diagram shape fields

Each shape is an object with a lowercase `kind`. Use only the fields on its line. A trailing ? means optional.

- point → x,y,visible?,tone?,emphasis?,key?,label?
- line or arrow → x,y,x2,y2,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?
- curve → x,y,x2,y2,control,visible?,tone?,emphasis?,key?,label?,control2?,stroke?,lineStyle?
- dimension or callout → x,y,x2,y2,text,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?
- rect → x,y,width,height,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?,fill?
- circle → x,y,r,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?,fill?
- ellipse → x,y,rx,ry,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?,fill?
- arc → x,y,start,end,r,visible?,tone?,emphasis?,key?,label?,marker?,stroke?,lineStyle?
- angle → x,y,r,start,end,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?
- sector → x,y,start,end,r,visible?,tone?,emphasis?,key?,label?,marker?,stroke?,lineStyle?,fill?
- polygon → points,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?,fill?
- polyline → points,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?
- label → x,y,text,visible?,tone?,emphasis?,key?,label?,align?
- trace → rows,xField,yField,visible?,tone?,emphasis?,key?,label?,stroke?,lineStyle?
- repeat → rows,shapes,visible?,xField?,yField?,rotateField?,scaleField?,keyField?,labelField?
- group → shapes,visible?,tone?,emphasis?,key?,label?,translateX?,translateY?,rotate?,scale?,originX?,originY?

Literal choices on shapes that accept the field. Only shapes with `fill` also accept `stroke:"none"`.

- tone:"default"|"muted"|"accent"|"success"|"warning"|"danger"
- stroke:"thin"|"normal"|"strong"
- lineStyle:"solid"|"dashed"|"dotted"
- fill:"none"|"soft"|"solid"
- marker:"point"|"arrow"
- align:"start"|"middle"|"end"
