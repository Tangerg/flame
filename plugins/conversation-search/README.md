# Conversation search

`flame.conversation-search` finds text rendered in the current conversation.
Open it with the Find in conversation command or `Mod+F`. Use Enter and
Shift+Enter to move between matches and Escape to return focus.

The plugin owns matches, highlights and search controls. The captured
transcript reader supplies message order, keeps its rows rendered while
search is open and reveals the requested range. Closing search or disabling
the plugin releases the rendered rows and clears highlights.
