# Drawing Flame icons

Author original SVGs. The construction reference is Marek Minor's
[The making of Cursor's icons](https://www.minoradventures.co/blog/the-making-of-cursors-icons).
Study the optical corrections and draw each master independently. Keep
third-party paths, fonts and brand marks out of the collection.

## Optical construction

Start with horizontal, vertical and diagonal strokes. Use round caps and
joins. Draw corner transitions into the centerline to keep inner corners
and diagonal tips clear. These reference spans include the nominal stroke.

| Shape | 16px master | 24px master |
| --- | --- | --- |
| Stroke | 1.25 | 1.5 |
| Square | 13 × 13 | 19 × 19 |
| Circle | 14 × 14 | 21 × 21 |
| Horizontal | 14 × 11 | 21 × 17 |
| Vertical | 11 × 14 | 17 × 21 |

Respect the object's proportions. A document stays tall, a folder wide.
Let round objects overshoot square ones. Position a mark in the usable
space below a fold, above a binding or inside a frame. Simplify detail
at the smaller size while preserving open counters.

Corners follow one scale, measured on the centerline. Choose the step by the
shorter side of the shape, or by the longer side of an open path.

| Shape | 16px master | 24px master |
| --- | --- | --- |
| Frame | 1.5 from 8 wide | 2.25 from 12 wide |
| Part | 1 from 5 wide | 1.5 from 7.5 wide |
| Detail, or a mark inside a base | 0.75 | 1.125 |

Never round a corner by more than a third of the side it ends. Circles, pills,
letters and arrowheads keep their own curves.

Use `currentColor`. Thin crowded intersections locally. Separate overlapping
objects in the paths so the gap works on any background. Keep complete
contours under cancellation marks. Use the shared diagonal `slash` for off
states and horizontal `strike` for strikethrough. Reserve the compact solid
square for Stop so it remains distinct from an unchecked box.

## Compare related actions

Keep the identifying part still when the action changes. Share the frame
through the catalog's `base` and the original object through `source`.
Compare the whole sequence at 14px and both master sizes.

- Panel actions keep the outer frame. Opening and closing the sidebar keep
  the left divider and point in opposite directions.
- Signal levels start at the same dot, audio levels at the same speaker
  and battery levels at the same cell. Each change must read in one color.
- Put the search handle at the lower right. Reuse `search-corner` for a
  search scoped to another object. Keep the lens and outer contour still
  across zoom actions. Keep the corners of Maximize for Fit to View, with
  the entire object visible inside them. Minimize turns the same corners in.
- A clock inside a message or folder identifies checkpoint scope. Use a
  history arrow for restore and a clockwise arrow for rerun. Reserve the
  skip arrow and bar for media.
- Keep the same A and horizontal stroke for both font size actions.
- Align heading baselines and chart axes. Keep the series identifiable
  when switching between line and area.

Inspect the source, the [package preview](README.md#add-or-change-an-icon)
and the actual control. Check dense junctions, inactive contrast, spacing
beside text and whether adjacent actions can be distinguished at a glance.
