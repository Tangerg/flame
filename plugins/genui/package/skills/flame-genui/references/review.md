# Compare revisions and recorded images

Keep evidence and interpretation distinct. Give the reader the change
itself, with a short reason only when needed. Avoid transcribing private
details into surrounding text.

For supplied revisions use Diff immediately. Keep the exact spelling,
line breaks and punctuation. Supply both texts
once. The reader can switch between changes, original and revised, then
copy a version. Omit the language for prose. For code pass a file extension,
such as `ts`. With both versions supplied, return just the Diff fence.

```a2ui render
root = Diff("Release note", "The preview may be delayed.", "The preview appears immediately.")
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
Keep the same descriptions outside the view if the files might be unavailable.
Use a Grid for side-by-side inspection when both images are readable at half width.

```a2ui render
root = Column([toggle, photo])
$/draft/after = false
toggle = Switch("Show revision", $/draft/after)
photo = Image(select($/draft/after, "input:2", "input:1"), select($/draft/after, "Revised layout", "Original layout"))
```

## Additional signatures

• Image(source, description, visible?)
• Switch(label, value, weight?*, disabled?, visible?, checks?*)
• Card(child*, weight?*, visible?)
• Dialog(label, child (component ID), visible?)
• Disclosure(label, child (component ID), expanded?*, visible?)
