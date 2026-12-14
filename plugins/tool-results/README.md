# Tool results

Enable this optional package in plugin management for specialized readers of
recorded Tool results. It has no backend. Opening history never reruns a
Tool, reconnects to a process or evaluates a historical producer's code.

## Which reader opens

The [declaration](package/io.github.tangerg.flame/declaration.json) selects
built-ins by original name and other results by recorded shape. A matching
built-in takes precedence. Equally ranked candidates without an explicit
preference leave the generic inspector visible. Running, missing or
unattributed results also use the generic inspector.

The [component](component/component.tsx) receives a frozen `context.toolResult`
for one settled call. It renders authored bytes, HTML and URLs as text.
Unknown formats and malformed pages keep the complete source. A known literal
answer stays literal even when it resembles JSON.

## Read the evidence

| Result | Scope |
| --- | --- |
| Discovery | The recorded selection, including unresolved names. |
| Shell | One output page with its original process handle, byte range and status. Expansion reveals that page only. |
| Search | The producer's count and coverage. Incomplete scans give a lower bound. A capped complete scan reports how many rows were retained. |
| Skill | One catalog or document page. A continuation records the exact `next_cursor` without fetching more data. |
| Applied changes | The recorded changes. An empty receipt alone establishes neither failure nor a write. |

## Find and copy

- **Find** searches captured content locally. Enter and Shift+Enter move
  between matches. Escape closes Find and returns to the reader.
- Ctrl/Cmd+A selects the material in the focused reader. A filtered list
  or collapsed preview selects the presented rows. Expanded output includes
  the whole captured log, including offscreen lines and trailing newlines.
- Command-output copy removes ANSI styling and preserves line boundaries.
  **Copy result** keeps the complete original result. Wrapping, filtering
  and paging never change its bytes.

The [shared recorded-result readers](../../sdk/typescript/component/src/recorded-result/index.ts)
own local selection, search and expansion. The plugin interprets the captured
fields. The Host owns the Tool disclosure, status and failure details.
