# Session investigation

Open **Trajectory** to inspect a Session's retained Run, Item and model
evidence. Filter by Run, type or text. A page describes one accepted cursor
range. Use a complete trajectory export for a single consistent document.

## Reading evidence

- Inspect the recorded source, IDs and time of an event. The attention filter
  highlights records for investigation. Approval decisions and execution
  outcomes are independent. A rejected Tool does not by itself prove the user
  denied it.
- Distinguish logical model work from physical provider attempts. A provider
  endpoint can belong to a Session without a Run. The Session-only filter
  includes these records. Record counts cannot be added to calculate usage.
- Search includes localized status labels and the redacted evidence. Recorded
  values retain original names, numbers, errors and available JSON. Redacted
  reasoning stays omitted. A missing result differs from an explicit `null`.

## Import and export

| Need | Choose |
| --- | --- |
| Readable history | Markdown from the selected renderer, including recorded Tool calls and results |
| Portable Session | Choose `archive` with `history.export`, stage the file for `restore`, then review and confirm `history.previewRestore` |
| Investigation or evaluation | `history.export` with `trajectory` from an idle Session, with child evidence when negotiated |

The [Runtime guide](../../runtime/README.md#portable-session-transfer)
describes size limits and busy-Session refusals. The
[Markdown renderer](backend/markdown.go) reads ranges of one captured
portable JSON archive. It renders complete text in place of offloaded
previews and preserves model-only text alongside the recorded result.
Runtime verifies the complete output before returning it. Removing the
renderer leaves portable JSON available.

Use the installed commands in the graphical client or type
`/export <markdown|archive|trajectory> [filename]` and `/import <path>` in the terminal.
The client owns local file access and confirmation. If an import reply is
lost, check the original command. After a graphical component reload, select
the same archive and workspace against the same store to recover its identity.

## Installed contributions

The Session action selects the current title and closes after a confirmed
save. A revision conflict keeps the draft and shows the latest title before
another save. If the outcome is unknown, check the original command before
editing again.
[Automatic titles](backend/title.go) use the original opening text and a
bounded utility-model call. Runtime commits a proposal only while it applies.

The selected [compaction strategy](backend/compaction.go) provides instructions
for one compaction. Runtime owns capacity checks, protected messages, model
calls and the history commit. An unavailable required strategy leaves history
intact. Select `continuity-compaction` for `flame.compaction.v1` to use this
package's strategy.

See the [release declaration](package/io.github.tangerg.flame/declaration.json)
and [shared build workflow](../README.md#build-a-distribution).
