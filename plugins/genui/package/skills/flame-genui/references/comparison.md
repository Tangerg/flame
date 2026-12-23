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
See `references/forms.md` for other controls.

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
• Diff(label, original, revised, language? (static), visible?)
  - label: Represents a string
  - original: Represents a string
  - revised: Represents a string
  - language: File extension for code. Omit for prose.
• Image(source, description, visible?)
  - source: Recorded image in this run: input:1, output:1 or tool:name:1.
  - description: Accessibility text for the image.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
