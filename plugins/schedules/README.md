# Schedules

Use Schedules for recurring work. Each firing opens a new Session, so include
the task, workspace and expected result in the instructions. Open the schedule
to check its next local start and follow the latest accepted Run. Runtime owns
the Run's progress and outcome.

## Create and edit

- Use five cron fields and a separate IANA time zone. For example,
  `0 9 * * 1-5` in `Asia/Shanghai` runs at 09:00 on weekdays in Shanghai.
  Descriptors, intervals and `CRON_TZ=` prefixes are refused. The Workbench
  writes the fields for a repeat chosen by the minute, hour, day, week or month
  and takes any other expression as a custom one.
- The Workbench starts from the browser's zone. The model Tool `schedules_create`
  accepts `time_zone`. Omitting it uses the host's named zone and fails if
  none is available. A stored zone survives a change to the host's clock settings.
- `schedules_list` returns the newest definitions first. Continue with
  `next_cursor` under the same filters. Inspect the ID and revision before
  using `schedules_update` or `schedules_delete`. Supply `expected_revision`
  and only the fields that should change. Typed commands use `expectedRevision`.
- Every accepted edit advances the revision, including a same-value patch.
  A firing can advance it too. On conflict, read the current definition and
  review the intended change. Metadata edits keep the next due occurrence.
  Changing the enabled cron or zone recalculates it.
- Set `enabled: false` to pause future claims. Resuming computes a new due
  time. Pausing or deleting a definition leaves captured work and existing
  Sessions intact.

For an immediate run, use `schedules_run` with the inspected ID. The typed
[manual operation](backend/manual.go) is `flame.schedules/runNow.v2`.
Its Session and Run IDs prove acceptance. Read the Run to check completion.

## Restart and uncertain delivery

The [background worker](backend/background.go) belongs to each enabled
installation. It operates with the UI closed and independently of the
provider selected for human commands. Disable the installation to stop new
admissions. Re-enable the same installation to recover its private state.

`PLUGIN_DATA/schedules.db` holds definitions, cursors and pending work.
Explicit working directories are resolved when a schedule is saved. Each
occurrence captures the same workspace ID. A missing or replaced directory
requires a new selection. Use a fresh plugin store with this schema.
A cron occurrence uses the schedule ID and due time. A manual firing uses
the original command. Both capture instructions, model selection, workspace,
caller and command scope before dispatch. The database stays bound to the
original Runtime store and generation. A new release has its own scope and
cannot start or reconcile a previous release's pending work. Later edits cannot
change an admitted firing. Each manual capture references one original
command. The worker selects only captures with no command reply. Settling the
reply updates the catalog in the same transaction, including after restart.

Runtime accepts a Session and Run together and retains that acceptance after
deletion. Only Runtime assigns these identities. A lost reply is recovered
from the original command receipt through `commands.get`.
A refusal, such as a missing workspace, model or project, settles that
occurrence and lets the next one use the current definition. A temporary
problem, an uncertain answer, and a project that is paused or has reached a
limit of its background work keep the original occurrence pending. A manual run
ends with any refusal, because it was asked for now. Do not create a replacement
command to recover an uncertain one.

## Development

See the [operation reference](package/io.github.tangerg.flame/contracts/API_REFERENCE.md),
[model Tools](backend/schedule.go), [schedule rules](internal/schedule) and
[manual dispatch](backend/manual.go). Change the [contract source](contractgen)
and run `make generate` for schema changes. Use the
[shared build workflow](../README.md#build-a-distribution).
