# Review generated answers

Run this optional evaluation from a prepared checkout. The
[case set](cases.mjs) pairs each prompt with an expected presentation and
an observable task for a reviewer. Only the prompt is sent. The scorer reads
Flame CLI events locally. It never contacts a model, executes actions or
prints answer text, tool arguments or credentials. Keep raw transcripts
private and outside version control.

## Capture one answer

Use an isolated Runtime and a fresh workspace with the target provider,
model, Skills provider and GenUI enabled. Use the same model settings and
budget when comparing builds. Keep the recorded plugin version alongside the results. A live CLI run creates a Session and can incur
cost. Run only explicitly authorized cases. Attachments and Reviews require
the extra setup printed by `--list`. Use test data exclusively.

```sh
node tooling/genui/evaluate.mjs --list
id=plans
prompt=$(node tooling/genui/evaluate.mjs --prompt "$id")
set -o pipefail
flame run --output-format streaming-json --max-model-calls 8 "$prompt" |
  node tooling/genui/evaluate.mjs --score "$id"
```

Use the regular CLI connection flags and `--file` for attachments. Keep the
default unattended approval policy for the comparison. Record canceled
tools separately. A completed Run may have been denied discovery and
offered only a follow-up message.

For supervised actions, build the Reviews example with the Runtime under
test. Install it in a disposable Runtime and use a fresh directory as the
workspace so approval can resume the Run. Before opening the Run, check
`tools.list` for the available GenUI and Reviews tools.
Record missing tools separately from failed render blocks. Review each
read and operation lookup in an interactive client. Verify cancellation
and confirmation by reading the Review from its owner. Keep supervised
results separate from unattended CLI runs.
A failed, interrupted or parked Run counts as an incomplete attempt.
The report records the outcome and any problem code or loss reason.
Preserve the CLI exit status as well as the report. With an existing
capture, replay without recording timing.

```sh
node tooling/genui/evaluate.mjs --replay plans < plans.ndjson
node tooling/genui/evaluate.mjs --summary < reports.ndjson
node tooling/genui/evaluate.mjs --compare baseline.ndjson < reports.ndjson
```

Keep one JSON report per line and one file per tested build. Compare identical
case sets. For the original two-round comparison use `distance` through
`validation`, once in each order. Report additional cases separately,
including the Chinese prompts, new tasks and supervised cases. Keep failed
attempts. Pair costs and latencies by prompt and round only when the same
observation exists for both builds. Report how many pairs were available. For repeated prompts set `round`
to the same round ID on each build. The comparison rejects ambiguous
or mismatched sets. It reports changed admissions and compares only
correctly routed text or admitted interactive answers. Each metric pairs
its own observed values. Deltas are candidate minus baseline per pair.

The summary separates plain answers and interactive requests. Count a plain
answer when a completed response has no render fence. For interactive requests
`generated` counts completed responses with render fences. Admission requires
every such block to pass. First tool, canceled first tools, missing Skill loads
and call limits include incomplete attempts. The first tool is a coarse
category, with `flame-genui` reserved for loading that specific Skill.
Missing observations have no timing or token value. Only successful reads of `flame-genui` count toward
`skillLoads` and `resourceReads`. `nonSkillCalls` counts tools other than Skill loads and resource reads. `scriptCalls` counts shell and script attempts, including failures. Inspect these when a local task stalls before its first text. `resourceErrors` counts unsuccessful
`read_skill_resource` calls across all Skills because rejected calls may
omit arguments. Measure correct plain answers and admitted interactive
answers separately. Every distribution reports its sample count, median and nearest-rank p90.
Model calls, active time, tokens (including reasoning and cache reads)
and estimated costs by currency use complete Runtime usage. Keep costs
from unsuccessful attempts when accounting for the actual evaluation.
The table of block outcomes counts all candidate blocks, including failures.
The CLI pipeline clocks text arrival, the first render fence opening,
the end of the first accepted fence and the final snapshot in milliseconds from scorer startup.
A missing, replaced or non-matching preview cannot supply arrival timing.
These are transport observations. Verify visible content and first usable
controls separately in the product. Also compare the cost of a simple
plain answer when changing which tools are visible in the initial request.

The first snapshot reporting a successful core load gives
`firstSkillReadyMs`. Its interval to the first fence includes further
model calls and transport. `skillToolMs` and `resourceToolMs` sum the
Runtime's own execution intervals for successful reads. An absent
timestamp leaves the measurement unobserved. `firstSnapshotMs` and
`lastResourceReadyMs` time the first snapshot and the snapshot showing
the last successful GenUI page read. `distinctResources` counts distinct
successful paths. `repeatReads` counts extra reads of an already loaded path.
`betweenReadsMs` measures the gaps between consecutive successful reads
on the Runtime clock. It includes work other than reading. An overlapping
or untimed pair has no gap sample.

For a breakdown by model request, export the original Session as a private
Runtime trajectory after it settles. Treat the file like a full conversation.
Join it to an evaluation report locally.

```sh
node tooling/genui/evaluate.mjs --with-trajectory session.trajectory.json < report.ndjson > timed.ndjson
```

The join checks Session, history, Run and model. `modelRounds` keeps
request offsets from Run creation, durations, time to first provider
output and token figures. `runToModelMs` and `lastModelStartMs` refer
to the first and last interaction requests. `firstModelOutputMs` and
`lastModelOutputMs` are durations from the respective request start.
Provider output can contain reasoning or a tool request. Keep these
measurements separate from preview text arrival. No message, request
body, tool arguments or draft is taken from the trajectory.

## Check the result of changing inputs

`--score` and `--replay` include `outcomeCheck` for the cases with
[explicit numerical expectations](outcomes.mjs). Run the `outcomes` suite
separately from earlier releases. The CLI receives the prompt alone.
The scorer opens a fresh surface from the actual answer with the A2UI
node resolver and form binding. It changes only unambiguous writable
draft controls using SDK setters. It never dispatches actions, contacts
plugins or writes back to the Session. These edits are independent of
history replay and excluded from arrival timing.

- `match` requires the requested default and edited values to agree in
  the same numeric reading slots across steps. For a visible
  `formatNumber` or `formatCurrency` result the probe evaluates its
  numeric input using the SDK in that node's data context. It does
  not interpret localized text. For search and curve
  cases the specified chart and table must also carry the expected
  key and value pairs. A different chart type fails the chart check even
  if its visible table has the right data. Row order can differ. A null
  observation cannot be filled with zero. If a reading disappears or
  becomes unrecognized text for a missing measure, the probe requires
  review. A title-only query must exclude metadata matches.
- `mismatch` identifies a different default, edit result, reading or data
  series. `review` marks an unrecognized presentation, ambiguous control
  or result requiring a person to interpret it. `notAdmitted` keeps an
  incomplete run or failed block visible. The summary groups IDs by
  outcome. Cases without a probe have no score in this group.
  `--compare` lists changes between two probed results in `outcomeChanges`,
  independently of presentation and admission regressions.
- This evidence concerns numeric bindings. It cannot verify wording,
  units, final recommendations, browser constraints, focus, actual
  visibility or elapsed time to an effective user action. Confirm those
  separately. Never infer `taskPassed` from `outcomeCheck`.

## Compare historical answers

Replay the same private CLI captures on both checkouts. Run after building
the matching plugin and Skill. Keep locale and time zone fixed. Optionally
supply a JSON array of edits for a specific capture, for example
`[{"block":1,"path":"/draft/count","value":0}]`. Number render blocks
from one. Use actual initialized draft fields from this answer. Edits
apply in order to an isolated SDK data model. They never click a button,
write to the Session or authorize an operation.

```sh
node tooling/genui/evaluate.mjs --replay local-registration edits.json < run.ndjson > previous.ndjson
# Repeat on the candidate checkout with output redirected to current.ndjson.
node tooling/genui/evaluate.mjs --compare-history previous.ndjson < current.ndjson
```

The report records plugin, catalog, protocol and SDK versions plus a digest
of the bundled Skill and its pages. It fingerprints the original response,
edit sequence, admitted graph, declared action targets, initial data and the
SDK's resolved node tree before and after each edit. The comparator pairs
by Run, refuses mismatched sources or edits and exits nonzero on changed
admission or semantics. When a complete preview exists, replay also
compares final meaning across the actual delivery boundaries and a
single chunk. Check `streamFailures` for streaming-only failures.
Review the actual answers behind any difference.
Check intentional rejections still expose the original source. Verify
display formatting, actual edits, action confirmation and delivery in
the installed client. Keep reports private along with the captures.

## Design and motion review

The 40 cases from `packing` through `one-linked-choice` cover natural
intent, composition, figures, motion and mixed responses. The summary
reports each suite separately. Routing measures the decision to render.
Qualification requires correct text routing or acceptance of every
interactive block. For cases specifying a count, `compositionPassed`
requires exactly that many accepted blocks in a completed answer.
Verify the order, connecting prose and independence in the client.

`renderBytes` measures UTF-8 inside candidate fences. `components` counts
component definitions in accepted graphs, before expanding templates.
Neither measures visual quality. `allClosedMs` records the final fence of
a fully accepted answer. Use the same comparison budget for fixed answers
and the short interactive tasks. Keep model or provider failures separate
from geometry that fails after editing. A second attempt after copying a
repair request belongs in a separate round. Never replace the original.

## Interaction coverage

The 18 cases from `decimal-tie` through `quarter-play` exercise decimal
decisions, grouped readings, selectable paths, gestures and playback.
For suites requiring a particular interaction, `capabilityPassed` requires
an accepted answer with that capability in **each** render block. Edit
means an input, record or shape selection, or local write button. Playback
and drag require declared playback and a handle respectively. Literal
hidden or disabled controls do not count. This structural test catches a
static table in place of an adjustable count. It cannot prove visibility
through a binding, a correct calculation, a usable layout or a working
gesture. Review those in the client.

`firstEditableFenceMs` records arrival of the closing fence for the first
accepted block declaring an edit. Missing timing on that block remains
missing. Keep it separate from `firstUsefulMs` measured in a client.
Regenerate reports from captures with the same scorer before comparing
capability counts across catalog changes.

For a contiguous preview matching the stored message, the scorer also
feeds the recorded chunks through the installed Express contract. The
first editable block has `earlyEdit` when a reachable editor with its
dependencies arrived in a chunk before closure. `firstEligibleMs` is that
chunk's arrival time. `textToEligibleMs` starts with the first text, while `openToEligibleMs` starts at `firstEditableOpenMs` for this same block. `eligibleLeadMs` measures the remaining time to the
same closing fence. A single-chunk block contributes a negative observation
to early coverage and no lead sample. A missing preview contributes
neither. `firstDeclarationMs` times the first strictly admitted root of
that editable block, including a root delivered at closure. `editableChunks`
counts chunks from opening through closing (inclusive). `deliverySpanMs`
times those two fence boundaries. `streamFailures` identifies blocks that passed whole-source
admission but failed during delivery. Replays never report live timings.

## Time to the first useful result

The `streaming` suite covers a drawing, a checked quote, a computed plot,
search with composed text, editable records, a path and a packing total.
For each client observation use the same public Run request clock in
milliseconds. Record the first editable block, not an earlier static one.
Keep these measurements separate from CLI timing. Use the rendered
`[data-genui-state]` and its `data-genui-closed` flag. Never infer closure
from animation preferences. No input, draft or answer text is needed.

Separate the first interface in a fresh client from later ones in the
same document. To investigate a short interaction window, observe the
public Session preview alongside the client for the same Run. Match its
bytes against the committed answer before using its fence boundaries.
Compare delivery span, time to the first control and input to visible
result. Replay the same opening and remaining source in a fresh client
and again in another conversation in that client. Holding a chunk for
inspection can prove early editing, but cannot measure a live lead.

- Record `firstSurfaceMs` when the first meaningful content is visible,
  `firstControlMs` at the first visible frame where the target is enabled,
  editable and usable, and `firstInteractiveMs` when it accepts an edit.
  Exclude disabled, read-only, hidden and provisional controls. Use null
  for an inspected case that never accepted an edit.
- Record `firstInputMs` at the accepted input event. Record `firstUsefulMs`
  at the first visible frame with the correct changed result and unit.
  Verify this result against the task, including the direction, selected
  record or result set. A correct initial value never qualifies. Include
  waiting for a late result in `inputToUsefulMs`.
- Record `clientClosedMs` when that block's closed flag first turns true
  and `clientFinishedMs` when the client observes the completed Run.
  `interactionLeadMs` and `usefulLeadMs` are signed. Positive means before
  closure. Retain a valid first result even if a later check fails. Give
  `firstUsefulMs` the value null only after reviewing a case that never
  produced the correct changed result. Omit unobserved fields entirely.
- With the result mounted, record successive accepted input events to
  visible correct frames as an array `feedbackMs`. The client summary
  pools these samples. The comparison pairs the p90 within each Run.
  Include zero counts for observed `unexpectedRemounts` and
  `prematureExternalActions`. Measure `maxControlShiftPx` as the greatest
  absolute vertical movement of the focused editor during ordinary
  appends at fixed viewport size, excluding intentional navigation.
- Check `editPreserved`, `focusPreserved` and `compositionPreserved` after
  ordinary appends, late defaults and closure. Use `recoveredReadOnly`
  after stopping or rejecting a preview. Record booleans only for
  inspected behavior. Report client failures even for rejected answers.

Review bad layouts and late or missing results alongside paired medians.
For complex tasks target a 20% shorter paired median to first useful
result. `changePercent` uses the relative difference per positive baseline.
For mounted local readings aim for p90 feedback within 50 ms.
Compare the same model, effort, prompt, delivery conditions and device.
Record sample counts. A small live sample or a replay does not establish
a general performance improvement. Treat lost edits, writes to the wrong
record and premature external actions as release blockers.

### First use, later use and reading time

The `interaction` suite adds a multi-input form, a decision with a tie,
a longer dataset, a seven-spoke wheel, Chinese composition and two
independent blocks. Keep the seven streaming cases as a separate control.
Record `effort`, `clientMode` (cold or warm) and requested `delayMs` for
each comparison. The summary groups these conditions separately and
comparison refuses mismatched conditions. Do not merge replay and live
observations. An absent observation is different from a reviewed failure.

`controlLeadMs` subtracts the first usable control from client closure.
`controlWindowMs` clamps only the available opportunity to zero.
`openAfterMs` counts observed windows strictly longer than 0, 300, 500
and 1,000 ms. These counts describe opportunities. For an actual delay
experiment, dispatch input after the chosen interval from readiness
while the rest of the reply continues at the recorded pace. Check the
real delay, time to correct feedback, late defaults, focus and further
edits. Treat each delay as an experimental condition.
Count long blocks by the matched preview delivery span of at least
1,000 ms for the first editable fence, independent of rendering speed.
Keep the denominators for accepted edits and correct results separate.

For a local preview trace set `performance.mark("flame.session")` before
opening a Session. Compare `flame.session.batch` and
`flame.session.preview` with the component connection and first paint.
Use the [Web loading trace](../../apps/web/README.md#verify) and set
`performance.mark("flame.genui")` before the first render. Inspect
`flame.genui.*` User Timing measures. `catalog` and `document` measure
catalog creation and document decompression inside module evaluation.
`grammar`, `display` and `stream` measure per-locale or per-block setup.
`compile`, `policy` and `project` time the SDK update, admission and
presentation for each emitted prefix.
Clear the mark before starting new streams to stop recording.
No tracing is enabled by default. Use one active opening at a time.
Record `firstMountMs` at the start of component connection and
`firstDrawMs` at the end of its first draw. Align these observations
and any preview times to the same client request clock. An independent
subscription can have different scheduling delays. Never add overlapping
spans or subtract a server timestamp from a browser clock.

## Review in the client

Open the recorded Session with the matching installation. Use the report's
`review` criterion to score the actual result and interaction. Check the
initial conclusion, units, changed result, hidden selections, reset, source
inspection and submission as applicable. Review compact and wide layouts,
keyboard navigation, dark mode and enlarged text. Check plain Markdown
with the renderer absent. Record task success and visual defects separately
from parser acceptance. Add a boolean `taskPassed` to each reviewed report
and rerun `--summary`. Score the initial meaning and units with
`meaningPassed`, the changed result and action with `interactionPassed`,
and readability with `presentationPassed`. Record `economyPassed` when
the response avoids duplicate results, redundant controls and invented
inputs. Record `motionPassed` after checking the paused state, manual
steps, interruption, replay and reduced motion. Use booleans only for observed
dimensions. The summary reports each denominator independently.
The cases from `fixed-comparison` through `linked-tabs` exercise routing,
signed and reversed scales, missing samples, copying and shared state.
The fence scanner finds candidates, while the
Markdown renderer decides actual top-level placement. A correct calculation
or pleasant layout cannot be inferred from parser acceptance alone.

Submit a valid form in a disposable Session and check the stored user message
for its source and exact fields. Try a reply that completes while the next
interactive block is still mounting. It must become usable without a component
error. Leaving the Session during setup must retire that mount.

The 30 prompts from `orbit-sweep` through `ramp` cover dynamic explanations.
Run them separately from the earlier comparison. Replays cannot supply live latency. Check pause, endpoints, keyboard, interruption,
reduced motion and remounts. In `reviews-handoff`, verify the selection against
the real query response and read the submitted fields from the new user item.
No command authorization carries over to the next turn.

The [UI lab](../../apps/web/lab/README.md) provides reproducible interaction
cases. Watch the live client during generation to measure time to useful
information, layout movement and input readiness. Replaying a conversation
only verifies the settled answer. Keep paid runs and browser interaction
outside default automated checks.
