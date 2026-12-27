# Tools

The settings page for the Tools that the model can call beyond the built-in
ones: which of them are offered, and which run without asking first. The page
has no backend. Runtime owns both decisions; the page reads them, sends
commands and shows the answers.

- `tools.list` is the one catalog. A Tool belongs to the plugin or MCP server
  that offers it, and the page names a plugin by the title its author gave it.
- **Enabled** decides for every Run that starts later. A Run that is under way
  keeps the Tools it began with.
- **Auto-approve** is the global rule about every call of the Tool, the same
  rule that the approval settings list. It holds for the exact release of the
  plugin, or the exact connection of the server, that offered the Tool. After
  a change of either, the Tool asks again.
- The two switches of a Tool are separate commands. A refused one says why and
  reads the page again. An unanswered one can be checked with its original key,
  and only that switch waits for it. Result checks stay below the search
  field even when the source is collapsed or filtered out. Checking returns
  focus to the switch if it is visible, otherwise to search.
- An answer never replaces what a later read has shown.
