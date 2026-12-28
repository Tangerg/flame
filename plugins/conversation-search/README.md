# Conversation search

Press `Mod+F` or choose **Find in conversation** and start typing, even while
the component loads. Enter and Shift+Enter step through matches. Escape
closes Find and returns focus without interrupting a Run.

Find searches the displayed conversation in message order. In code, it
matches the original spacing across syntax colors and visual wraps.
The [range matcher](component/messageRanges.ts) follows the selected
occurrence as lines render again. The transcript keeps rows available
during search. Closing Find or disabling the plugin releases the rows
and clears highlights. Closing Find keeps the reader at the current
passage, including within a table or code block. Toggling the Dock by
pointer or keyboard keeps a visible match in view. If the reader scrolls
away, changing the pane width leaves that new position alone. Press Enter
to return to a match.
