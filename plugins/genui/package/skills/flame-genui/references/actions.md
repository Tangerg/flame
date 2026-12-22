# Installed plugin actions

Use these steps only for a button that should invoke a real method.
For a form that continues the conversation use `followup`.

1. Find `genui_operations` with `search_tools`. Call it with an empty object.
   Page with the returned `next_offset` as `offset` if needed.
2. Choose the installed method. Call the tool again with `installation_id`,
   `contribution`, and `method` exactly as listed. For installation scope omit
   `target`. For another scope give `target` with the listed `scope` and the
   exact `reference` of the user's intended object. Resolve ambiguity first.
3. Read `method_json` for the input schema and output shape. Use the exact
   returned `action` string as the first argument of `Event` and a map of
   method input fields as the second. Bind intended user inputs explicitly.
   Add `?areComponentsValid` to check the fields this method needs.
   The identifier belongs only to this run. Never copy an earlier identifier.
4. Label the button with its concrete effect and target. A command requires
   confirmation. No method runs just because an interface appears.
5. Read results under `$/data/operations/<action>`, replacing the entire
   placeholder with the returned identifier. The record contains `status`
   and success `data`, failure `error`, or in-flight `chunk` for a stream.
   Bind a table or chart to a known array in the result. Never initialize
   or edit this subtree.

For a command on a selected result, read `references/data.md`. Derive the
current record with `lookup` on the same filtered rows, gate the command
with `?required` on that record and bind its fields into the method input.
Include any expected revision from that record. Show the target and effect
of the command before confirmation. A hidden key alone is insufficient.

If a method is unavailable or cannot be identified, omit its button and
explain how to proceed. Never represent a selection as an executed action.
