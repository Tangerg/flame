# Conversation search

`flame.conversation-search` finds text rendered in the current conversation.
Open it with the Find in conversation command or `Mod+F`. Use Enter and
Shift+Enter to move between matches and Escape to return focus.
The search field keeps the literal query. When the conversation narrows,
the match count and navigation buttons move together below the field.
On cold start the Host accepts typing before this component registers `find`.
The command continues from the opening text and selection after any input
composition finishes. Escape returns to the opener without stopping a Run.

The plugin owns matches, highlights and search controls. The captured
transcript reader supplies message order, keeps its rows rendered while
search is open and reveals the requested range. Closing search or disabling
the plugin releases the rendered rows and clears highlights.

For code literals, the reader supplies the presented lines. Find matches each line with its
original spacing, including phrases that cross syntax colors or wrap on screen.
Next and Previous reveal the highlighted characters inside the code reader.
If the renderer replaces a line, Find refreshes its ranges and retains the
selected occurrence and keyboard focus.
