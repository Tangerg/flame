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
  Use `references/calculations.md` for expressions.

```a2ui render
root = Column([flow, note])
$/draft/node = "api"
flow = Diagram("Choose a request stage", 320, 86, [{kind:"rect",x:8,y:16,width:112,height:54,key:"api",label:"API"},{kind:"label",x:64,y:43,text:"API"},{kind:"arrow",x:126,y:43,x2:194,y2:43},{kind:"rect",x:200,y:16,width:112,height:54,key:"db",label:"Storage"},{kind:"label",x:256,y:43,text:"Storage"}], {value:$/draft/node})
note = Text(select(equals($/draft/node,"db"),"Storage reads the record.","The API checks the request."), _, _, required($/draft/node))
```

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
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
    * value - The selected key. Bind below /draft in a view.
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
