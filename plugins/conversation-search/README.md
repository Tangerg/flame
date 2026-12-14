# Conversation search

Press `Mod+F` or choose **Find in conversation** and start typing, even while
the component loads. Enter and Shift+Enter step through matches. Escape
closes Find and returns focus without interrupting a Run.

Find searches the displayed conversation in message order. In code, it
matches the original spacing across syntax colors and visual wraps.
The [range matcher](component/messageRanges.ts) follows the selected
occurrence as lines render again. The transcript keeps rows available
during search. Closing Find or disabling the plugin releases the rows
and clears highlights.
