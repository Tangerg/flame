# Illustrate a relationship

Use Diagram when changing a parameter or selecting an object clarifies the
answer. For static flows use Markdown Mermaid. Give a useful caption and a
text description of the relationship. Use a fixed logical width and height.
The origin is at top left. Positive y points down. Leave room for labels.
Coordinates, dimensions, text and emphasis accept bindings or functions.

```a2ui render
root = Column([radius, drawing, area])
$/draft/r = 40
radius = Slider("Radius", 5, 70, $/draft/r, 65)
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
flow = Diagram("Choose a request stage", 320, 86, [{kind:"rect",x:8,y:16,width:112,height:54,key:"api",label:"API"},{kind:"label",x:64,y:43,text:"API"},{kind:"arrow",x:126,y:43,x2:194,y2:43},{kind:"rect",x:200,y:16,width:112,height:54,key:"db",label:"Storage"},{kind:"label",x:256,y:43,text:"Storage"}], {value:$/draft/node})
note = Text(select(equals($/draft/node,"db"),"Storage reads the record.","The API checks the request."), _, _, required($/draft/node))
```

For steps, keep a single position in the draft. Bind emphasis and the
explanation to that position. Provide keyboard-accessible navigation.
Pass writes directly to buttons with an initialized, quoted draft path.

```a2ui render
root = Column([current, explanation, navigation])
$/draft/step = 1
current = Metric("Step", $/draft/step, "of 3")
explanation = Text(select(equals($/draft/step,1),"The client sends a request.",select(equals($/draft/step,2),"The service reads storage.","The client receives the result.")))
navigation = ButtonGroup([back, next], "Request stages")
back = Button(prevLabel, _, adjustValue("/draft/step",-1,1,3), _, equals($/draft/step,1))
prevLabel = Text("Previous")
next = Button(nextLabel, _, adjustValue("/draft/step",1,1,3), _, equals($/draft/step,3))
nextLabel = Text("Next")
```

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Badge(text, tone? (static), visible?)
  - text: Represents a string
  - tone: Must be one of: 'default', 'accent', 'success', 'warning', 'danger'
• ButtonGroup(children, label, visible?)
  - label: Represents a string
• Diagram(label, width (static), height (static), shapes (static), selection? (static), visible?)
  - label: Represents a string
  - shapes: Logical coordinates, y increases down. Use clockwise degrees for arcs.
    List of maps keys:
    * x - Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
    * y - Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
    * tone
    * emphasis - A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
    * key
    * label - Represents a string
    * kind
  - selection: Map with keys:
    * value - Represents a string
• Divider(axis? (static), weight? (static), visible?)
  - axis: The orientation of the divider. Must be one of: 'horizontal', 'vertical'
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
• Icon(name (static), label?, visible?)
  - name: Must be one of: 'add', 'arrowBack', 'arrowForward', 'calendarToday', 'check', 'close', 'delete', 'edit', 'favorite', 'home', 'refresh', 'search', 'star'
  - label: Represents a string
• Tabs(tabs (static), weight? (static), visible?)
  - tabs: An array of objects, where each object defines a tab with a title and a child component.
    List of maps keys:
    * title - The tab title.
    * child - The ID of the child component.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• add(a, b)
  - Description: A numeric estimate or null when unavailable.
• adjustValue(path, delta, min?, max?)
• clamp(value, min?, max?)
• compare(a, b, op)
• divide(a, b)
  - Description: A numeric estimate or null when unavailable.
• not(value)
  - Description: Performs a logical NOT operation on a boolean value.
  - value: The boolean value to negate.
• power(a, b)
  - Description: A numeric estimate or null when unavailable.
• setValue(path, value)
  - value: A value that can be a literal, a path, or a function call returning any type.
• sqrt(value)
• subtract(a, b)
  - Description: A numeric estimate or null when unavailable.
• toggleValue(path)
