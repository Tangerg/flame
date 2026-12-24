# Open upstream issues

Describe the library behavior in terms another consumer could reproduce.
Record its impact on Flame separately, along with the evidence that would
justify revisiting the integration. Keep product decisions in Flame.

## MCP Go SDK fork

Scope, Frame and Flame use `Tangerg/go-sdk`, upstream
`modelcontextprotocol/go-sdk` with local patches for elicitation content, exact form
values and numeric bounds, schema number precision, frame budgets and
cancellation across shutdown. The fork retains the received `CallToolResult`,
validates result states and required content fields, preserves precise
metadata and annotations, and distinguishes missing payloads from empty
strings and structured null.
The transport also distinguishes local pre-send rejection from a lost reply,
reports HTTP status, scopes OAuth token acquisition to each request and
rejects repeated pagination cursors. Its SSE reader preserves committed
cursor updates and resets across reconnects, bounds each wire block and
closes the response stream as soon as the call finishes. The JSON-RPC decoder checks envelope
shape and required error fields before decoding payloads. Return to the
released SDK when upstream supports these guarantees and the MCP integration
checks pass.

## Frame browser commands after their resource ends

`Bridge.AcquirePlan` and `Bridge.Publish` of Frame v0.30.0 forget an operation
together with the resource it created. A copy of the request that arrives later
runs again. It puts a withdrawn publication back or opens a second Use that no
Runtime closes.

Flame publishes nothing at run time. A late copy of `host.acquire` fails with
`recovery_required`, because the new Use differs from the recorded one. That Use
still protects its release until the document seals its realm.

Remove this entry with the first Frame release that contains commit `253c8eb`.
That release settles a lost acquisition itself, so also remove the receipt lookup
and the repeated request from [component acquisition](../../apps/web/src/features/plugins/adapters/componentLifetime.ts).

## Frame claims of a stored release

`Store.Acquire` of Frame v0.30.0 reads and hashes every file of a release before
it returns the claim. Each claim repeats this, even while another one holds the
same release. A caller that needs a single file pays for all of them: on Apple
silicon the claim of a 66 MB release takes 31 ms, and reading one 61 KB file
through it takes 0.6 ms.

Runtime claims a release only where it uses the files, so listing installations
and calling Tools no longer pay for it. Every component module, locale and Skill
file still costs one read of its whole package.

Remove this entry when Frame proves a single file by itself or shares the proof of
an open claim, and read [package resources](../../runtime/internal/adapter/integration/pluginpackage/releases.go)
that way.

## Frame copies of an executable

The runner of Frame v0.30.0 writes a private copy of the executable for each
process and removes it after the exit. macOS checks every new executable file on
its first run, which takes longer the larger the file is. On Apple silicon the
first run of a copy takes 0.96 s for Node (147 MB), 0.51 s for a 65 MB program and
0.22 s for one of 16 MB. A second run of the same copy takes 10 to 20 ms.

Every start of an installed backend pays for this. The first call of a Node
backend takes 1.2 s.

Remove this entry when the runner reuses one verified copy per digest.

## Frame and Scope JSON Schema releases

Frame v0.30.0 reads `jsonschema.ResourceURIPattern`, which Scope removed in
`jsonschema/v0.82.0`. A module that selects Frame v0.30.0 together with Scope
v0.82.0 or later does not compile.

Runtime and the Go SDK need both, so Flame stays on Scope v0.81.0. Upgrade Scope
with the first Frame release that owns that pattern, and remove this entry.

## A2UI parser dependency

`@a2ui/web_core@0.19.1` and `@a2ui/react@0.17.3` read Zod 3 internals and depend on
`zod@^3.25.76`. No release in that range is covered by the fix for
[GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5).

Remove the `zod3` alias GenUI writes its schemas with when A2UI runs on Zod 4
([#4884](https://github.com/a2ui-project/a2ui/pull/4884)). Reject an unknown component
property and read the child references of a `Button` to check.

Retest the installed GenUI catalog and bounded Express admission when that
dependency advances. Until then, Flame limits the incoming [Express source](../../plugins/genui/component/expressSurface.ts)
and bounds the [surface graph and action context](../../plugins/genui/contracts/capacity.ts)
by size, node count and depth. Graph checks run after compilation.

The Express stream in `@a2ui/agent@0.4.1` spends increasing time on long
runs of spaces and tabs even with `wrapped: false`. Padding the same short
form with 1,024, 2,048 and 4,096 spaces raised median parsing and admission
CPU time from 2.3 ms without padding to 4.7, 11.0 and 32.8 ms locally.

GenUI bounds consecutive horizontal whitespace before feeding the SDK.
This also limits literal strings because rewriting them would change the
answer. Revisit the bound when an SDK release processes padded blocks in
linear time. Check streamed and complete input against the same examples.

## TanStack Hotkeys recording guard

The [recording guard](https://github.com/TanStack/hotkeys/blob/main/packages/hotkeys/src/_recording-guard.ts)
keeps a captured key pending if WebKit drops its release. A new press of the
same shortcut can then be ignored after recording ends. The
[Web build](../../apps/web/vite.config.ts) clears that pending entry on a new
non-repeating keydown and preserves the guard for repeats.

Remove the transform when the selected release handles that press itself.
Verify in the packaged macOS app by recording Command+K, canceling its
reassignment, and immediately pressing Command+K to open session search.

## Oolong line breaks in Chinese prose

Oolong UI v0.45.0 prefers spaces when wrapping a line, then falls back to
grapheme boundaries. In a narrow transcript this can leave closing punctuation
alone on a row. For example, `text.Of("甲乙。", grid.Style{}).Wrap(4)` produces
`甲乙` and `。`. Inserting breaks in the Markdown source would change the text
used for search, selection and copying.

A run of Chinese text without spaces also wraps as one word. When it does not
fit beside the Latin word before it, the whole run moves down and the row above
ends early, so mixed prose has a ragged right edge.

Remove this entry when Oolong supports punctuation-aware wrapping in Markdown
paragraphs. Resize a mixed Chinese and Latin reply across the break and check
that the punctuation stays with the preceding text, the search match stays
selected and copying restores the original paragraph.

## Oolong tab stops

`text.TabStop` is fixed at eight cells through Oolong UI v0.45.0. Go code in a
reply, a file preview or a diff indents twice as far as readers expect and
wraps early in a narrow terminal. Expanding tabs before rendering would put
spaces into copied code.

Remove this entry when the tab width can be set for displayed text. Open a Go
file in the reader, check that each level indents by four cells and that a copy
still contains tabs.

## Oolong match reveal

In Oolong UI v0.45.0, `Transcript.RevealMatch` finds its target by the text of
the item. When that item changes, the target is dropped: a match in view no
longer stays there across a resize, and a step taken since the last frame never
scrolls. `RevealBlock` survives the same change. In a log that keeps growing,
the key for the next match then does nothing.

Flame's [reader search](../../apps/cli/internal/delivery/terminal/transcript_search.go)
notes in each frame whether the match belongs in view and reveals it again
after the rescan. Remove that record when Oolong keeps a revealed match until
the next scroll command. Select a row of a running command, wait for new
output, press `n`, then make the window smaller.

## Oolong clicks during a repaint

Oolong UI v0.45.0 drops a press that arrives while the next frame is prepared or
written, although the frame it was aimed at is still on the screen. While a frame
is pending, `Root.CaptureInput` ties the press to that frame only, and during a
write `Writer.WrittenAt` knows no frame. A program that repaints every 16 ms lost
about 2 of 100 presses on Apple silicon.

In Flame, a click can do nothing while a reply streams or the first screen
settles. A terminal test that clicks as soon as it sees a label can fail for the
same reason, more often on a slow machine.

Remove this entry when Oolong delivers such a press if both frames show the same
target under the pointer. To check, repaint one row on every frame, press a
control in another row 300 times and count the presses that arrive.

## Oolong editor reflow

In Oolong UI v0.45.0, place the caret near the end of a wrapped draft in
a height-limited editor, then narrow the window. The caret can leave the
viewport as earlier lines wrap. Setting the cursor again splits the undo
group even if the position is unchanged.

Flame uses the last editor frame and Oolong's layout and scroll APIs to
reveal the caret or preserve the first visible text after manual scrolling.
Remove this adjustment when the editor handles both cases across a resize.
Check selection replacement, a single undo across widths and a draft
restored after a history preview.
