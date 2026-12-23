# Compare revisions and recorded images

Use Diff for two exact versions of a document or snippet. Supply both texts
once. The reader can switch between changes, original and revised, then
copy a version. Omit the language for prose. For code pass a file extension,
such as `ts`. Use the workspace Diff view to inspect actual Git changes.

```a2ui render
root = Diff("Release note", "The update may fix the issue.", "The update fixes the missing preview.")
```

Use Image only for an image that already exists in this run. Describe what
the reader should notice. Index images starting at 1.

- `input:1` is the first image in the latest preceding applied user message
  with images. `output:1` uses the latest preceding assistant message with images.
- `tool:capture:1` selects the first image from the latest successful tool
  named `capture`. Use the recorded tool name. Only embedded raster bytes in
  its portable media content are available.
- Only PNG, JPEG and WebP are supported. Never write paths, URLs, base64,
  SVG, scripts or made-up references. Loading starts after the reply finishes.
  No tool is called to render or replay the image.

When the user supplied two images, use one choice to switch between them.
Use a Grid for side-by-side inspection when both images are readable at half width.

```a2ui render
root = Column([toggle, photo])
$/draft/after = false
toggle = Switch("Show revision", $/draft/after)
photo = Image(select($/draft/after, "input:2", "input:1"), select($/draft/after, "Revised layout", "Original layout"))
```

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Card(child (static), weight? (static), visible?)
  - child: The ID of the single child component to be rendered inside the card. To display multiple elements, you MUST wrap them in a layout component (like Column or Row) and pass that container's ID here. Do NOT pass multiple IDs or a non-existent ID.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
• Dialog(label, child (component ID), visible?)
  - label: Represents a string
  - child: The unique identifier for a component, used for both definitions and references within the same surface.
• Diff(label, original, revised, language? (static), visible?)
  - label: Represents a string
  - original: Represents a string
  - revised: Represents a string
  - language: File extension for code. Omit for prose.
• Disclosure(label, child (component ID), expanded? (static), visible?)
  - label: Represents a string
  - child: The unique identifier for a component, used for both definitions and references within the same surface.
• Grid(children, columns? (static), visible?)
• Image(source, description, visible?)
  - source: Recorded image in this run: input:1, output:1 or tool:name:1.
  - description: Accessibility text for the image.
• Switch(label, value, weight? (static), disabled?, visible?, checks? (static))
  - label: The text to display next to the checkbox.
  - value: The current state of the checkbox (true for checked, false for unchecked).
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
