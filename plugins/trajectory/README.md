# Session investigation

Open **Trajectory** to inspect a Session's retained Run, Item and model
evidence. Filter by Run, type or text. A page describes one accepted cursor
range. Use a complete trajectory export for a single consistent document.

## Reading evidence

- A row says what a Run, message, call or Tool did, when, and for how long. Open
  it for the recorded words, input and output. A Run opens with its own usage
  and cost. Record counts cannot be added to calculate usage.
- A model call is one request to a provider. It opens with the model's answer,
  its usage and cost, or the reason for its failure. A call can also belong to a
  Session without a Run, and the Session-only filter includes these records.
- A Tool's executions are read with their call. More than one execution is listed
  with its times. One whose call is on another page stands alone.
- A completed patch lists the files in its receipt. Expand the row to
  see the approved input. If an edit changed during approval, open the
  raw record to compare it with the original proposal.
- The filters and page controls stay in place while you read. A Run keeps
  its start time and opening request when it spans pages. If a page fails
  to load, retry it without losing the page on screen.
- The attention filter highlights records for investigation. Approval decisions
  and execution outcomes are independent. A rejected Tool does not by itself
  prove the user denied it. An incomplete execution is ordinary: a Tool gives
  way while its Run waits for an answer.
- A duration leaves out the wait for an approval. An ending that nobody
  observed has none.
- The raw record holds the source, IDs, original names, numbers and errors. It
  pairs the frozen trace with the related record as it was read for this page.
  Redacted reasoning stays omitted. A missing result differs from an explicit
  `null`.
- Search covers the raw records and the localized status labels.

## Import and export

| Need                        | Choose                                                                                                                 |
| --------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Readable history            | Markdown from the selected renderer, including recorded Tool calls and results                                         |
| Portable Session            | Choose `archive` with `history.export`, stage the file for `restore`, then review and confirm `history.previewRestore` |
| Investigation or evaluation | `history.export` with `trajectory` from an idle Session, with child evidence when negotiated                           |

The [Runtime guide](../../runtime/README.md#reviewing-and-changing-history)
describes size limits and busy-Session refusals. The
[Markdown renderer](backend/markdown.go) reads ranges of one captured
portable JSON archive. It renders complete text in place of offloaded
previews and preserves model-only text alongside the recorded result.
A Tool Item keeps the proposed and edited arguments on its body. Its
`invocation.output` distinguishes JSON in `details` from text or media in
`content`. The renderer also distinguishes a call that returned no content
from one with no recorded result.
Runtime verifies the complete output before returning it. Removing the
renderer leaves portable JSON available.

Use the installed commands in the graphical client or type
`/export <markdown|archive|trajectory> [filename]` and `/import <path>` in the terminal.
The client owns local file access and confirmation. The graphical client
imports into the active session's folder or the folder selected for a new
session when the command began. With no folder selected it shows the Runtime's
default folder for confirmation. Before replacing a session the graphical
client shows its current title and the incoming title
if it differs. To check a lost import reply after a component reload, select
the same archive and workspace against the same store. Checking the earlier
import preserves later changes.

## Installed contributions

The Session action selects the current title and closes after a confirmed
save. A revision conflict keeps the draft and requires a successful read of
the latest title before another save. If the outcome is unknown, check the
original command before editing again.
[Automatic titles](backend/title.go) use the original opening text and a
bounded utility-model call. If the model returns multiple lines, such as a
table, the plugin uses the first line of the opening request instead.
Runtime commits a proposal only while it applies.

The selected [compaction strategy](backend/compaction.go) provides instructions
for one compaction. A direction from the user follows them. Runtime owns capacity
checks, protected messages, model calls and the history commit. An unavailable
required strategy leaves history intact. Select `continuity-compaction` for
`flame.compaction.v1` to use this package's strategy.

See the [release declaration](package/io.github.tangerg.flame/declaration.json)
and [shared build workflow](../README.md#build-a-distribution).
