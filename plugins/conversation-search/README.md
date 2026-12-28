# Conversation search

Press `Mod+F` or choose **Find in conversation** and start typing, even while
the component loads. Enter and Shift+Enter step through matches. Escape
closes Find and returns focus without interrupting a Run. The field
shares the Session title bar so it cannot cover the first match.

Find searches the displayed conversation in message order. In code, it
matches the original spacing across syntax colors and visual wraps.
The [range matcher](component/messageRanges.ts) follows the selected
occurrence as lines render again. The transcript keeps rows available
during search. Closing Find or disabling the plugin releases the rows
and clears highlights. Closing Find keeps the reader at the current
passage, including within a table or code block. Enter centers a result
with its surrounding lines where space permits. A single result already
at the center stays still. Opening, closing or
resizing the Dock keeps a visible match at the same height. If the reader
scrolls away, changing the pane width leaves that new position alone.
Press Enter to return to a match.
