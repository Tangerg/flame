# Illustrate a relationship

Use Diagram when changing a parameter or selecting an object clarifies the
answer. For static flows use Markdown Mermaid. Give a useful caption and a
text description of the relationship. Use a fixed logical width and height.
The origin is at top left. Positive y points down. Leave room for labels.
Coordinates, dimensions, text and emphasis accept bindings or functions.
A Slider includes exact entry. A selectable Diagram supports keyboard use.
Avoid preset buttons or a second selector unless explicitly requested.

```a2ui render
root = Column([radius, drawing, area])
$/draft/r = 40
radius = Slider("Radius", 5, 70, $/draft/r, steps=65)
edge = add(100, $/draft/r)
drawing = Diagram("Radius from the center to the rim", 200, 160, [{kind:"circle",x:100,y:80,r:$/draft/r,tone:"accent"},{kind:"line",x:100,y:80,x2:edge,y2:80},{kind:"point",x:100,y:80},{kind:"label",x:100,y:64,text:"r"}])
area = Metric("Area", round(multiply(3.141593,multiply($/draft/r,$/draft/r)),2), "units²")
```

- Use a literal array of shapes. Point, circle, label and rect start at
  `x,y`. A rect uses top left, `width,height`. A circle uses center and `r`.
  Label text is plain. Optional `align` is start, middle or end.
- Line and arrow go from `x,y` to `x2,y2`. An arc uses center `x,y`, radius
  `r`, and `start,end` in clockwise degrees from right, at most one turn.
  Polyline uses `points:[{x:10,y:20},{x:30,y:40}]`.
- Optional `tone` is default, accent, success, warning or danger. Use
  `emphasis` for an active step. For direct selection give each target a
  unique string `key` and an accessible `label`. Omit keys on decorations.
  Keep coordinates in the logical canvas at every slider position.

```a2ui render
root = Column([flow, note])
$/draft/node = "api"
flow = Diagram("Choose a request stage", 320, 86, [{kind:"rect",x:8,y:16,width:112,height:54,key:"api",label:"API"},{kind:"label",x:64,y:43,text:"API"},{kind:"arrow",x:126,y:43,x2:194,y2:43},{kind:"rect",x:200,y:16,width:112,height:54,key:"db",label:"Storage"},{kind:"label",x:256,y:43,text:"Storage"}], selection={value:$/draft/node})
note = Text(select(equals($/draft/node,"db"),"Storage reads the record.","The API checks the request."), visible=required($/draft/node))
```

For steps, keep a single position in the draft. Bind emphasis and the
explanation to that position. Provide keyboard-accessible navigation.
Pass writes directly to buttons with an initialized, quoted draft path.
Use `setValue("/draft/step",1)` for direct selection and `toggleValue`
for a boolean. Icon names include "add", "check", "close", "arrowBack",
"arrowForward" and "refresh". Give standalone icons a label.

```a2ui render
root = Column([current, explanation, navigation])
$/draft/step = 1
current = Metric("Step", $/draft/step, "of 3")
explanation = Text(select(equals($/draft/step,1),"The client sends a request.",select(equals($/draft/step,2),"The service reads storage.","The client receives the result.")))
navigation = ButtonGroup([back, next], "Request stages")
back = Button(prevLabel, action=adjustValue("/draft/step",-1,1,3), disabled=equals($/draft/step,1))
prevLabel = Text("Previous")
next = Button(nextLabel, action=adjustValue("/draft/step",1,1,3), disabled=equals($/draft/step,3))
nextLabel = Text("Next")
```

## Additional signatures

• power(a, b)
• sqrt(value)
• clamp(value, min?, max?)
• Diagram(label, width (static), height (static), shapes (static), selection? (static), visible?)
• ButtonGroup(children, label, visible?)
• Tabs(tabs (static), weight? (static), visible?)
• Divider(axis? (static), weight? (static), visible?)  axis="horizontal"|"vertical"
• Icon(name (static), label?, visible?)  name="add"|"arrowBack"|"arrowForward"|"calendarToday"|"check"|"close"|"delete"|"edit"|"favorite"|"home"|"refresh"|"search"|"star"
• Badge(text, tone? (static), visible?)  tone="default"|"accent"|"success"|"warning"|"danger"
• setValue(path, value)
• toggleValue(path)
• adjustValue(path, delta, min?, max?)
• not(value)
