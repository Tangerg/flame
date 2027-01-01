# Session context

`flame.session-context` shows what fills the context of a session, and compacts
the conversation when asked.

In the workbench, `/context` opens the panel next to the model picker.
`/compact` compacts the conversation. The text after it, or in the field of the
panel, says what the summary should keep. The gauge appears on its own once the
context is half full. In the terminal, the same two commands are `/context` and
`/compact <what to keep>`.

Runtime owns both facts. `sessions.context` measures what the next request will
carry, and `sessions.compact` starts a Run that writes the summary. The Run
stands in the conversation, can be stopped, and holds back a message that is
sent meanwhile. How a summary is written belongs to the plugin that offers
`flame.compaction.v1`. This plugin has no backend and keeps nothing.

Automatic compaction does not need this plugin. Turning it off removes the
gauge and the commands.
