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
- Each schedule keeps the workspace chosen for it. A replacement folder at
  the same path needs a new selection. Editing the title or instructions
  leaves the schedule attached to the original workspace.
- The typed create command takes a Runtime `locator`. Select a workspace by
  `{"kind":"root","rootId":"…"}`, enter a directory with
  `{"kind":"hostPath","path":"/work/project"}`, or choose `{"kind":"default"}`.
  The model Tool uses `root_id` from `workspace_id`. Omitting `locator`
  selects the default workspace on `schedules_create` and keeps the original
  workspace on update. To clear a selection, send the default locator.
- `schedules_list` returns the newest definitions first. Continue with
  `next_cursor` under the same filters. Inspect the ID and revision before
  using `schedules_update` or `schedules_delete`. Supply `expected_revision`
  and only the fields that should change. Typed commands use `expectedRevision`.
- Every accepted edit advances the revision, including a same-value patch. A
  firing does not. On conflict, read the current definition and review the
  intended change. Metadata edits keep the next due occurrence. Changing the
  enabled cron or zone recalculates it.
- Set `enabled: false` to pause. Resuming computes a new due time. Pausing or
  deleting a definition withdraws an occurrence that has not started yet and
  leaves existing Sessions intact.

For an immediate run, use `schedules_run` with the inspected ID. The typed
operation is `flame.schedules/runNow.v2`. Its Session and Run IDs prove
acceptance. Read the Run to check completion.

Definitions are listed in creation order, newest first. `latestRun` names the
most recent firing that started a Run. `latestRefusal` says why the newest
settled firing did not start one, until a later firing does. The order is
fixed when the backend saves the definition or captures the firing. Clock
corrections and delayed replies do not reorder them.

## Restart and uncertain delivery

The [background worker](backend/background.go) belongs to each enabled
installation. It operates with the UI closed and independently of the
provider selected for human commands. Disable the installation to stop new
admissions. Re-enable or update the same installation to continue its pending
work.

`PLUGIN_DATA/schedules.db` holds definitions and firings, and belongs to the
Runtime store that it first connected to. Explicit working directories are
resolved when a schedule is saved. A missing or replaced directory requires a
new selection.

A [firing](internal/schedule/firing.go) is either an occurrence, named by its
schedule and due time, or a run that a command asked for. It captures the
instructions, model selection, workspace and caller, so later edits do not
change it. Every [attempt](backend/runs.go) to start it has the same key.
Runtime accepts a Session and Run together, assigns their identities and
answers a repeated attempt with the Run that it already started. The Run or the
refusal replaces the capture. The catalog and the receipt of the requesting
command both read that end.

Pausing or deleting a schedule replaces the pending automatic capture with
the command that withdrew it. Runtime retires the original opening key so a
request still in transit cannot create a Session after confirmation. If
Runtime already admitted the Run, the plugin records that Run instead. A
missing reply leaves the command unconfirmed. The worker continues the same
withdrawal on its next scan or restart. While a pause awaits confirmation,
further edits and deletion return `withdrawal_pending`. Manual runs keep
their own keys and are independent of the pause.

A refusal, such as a missing workspace, model or project, ends the firing and
lets the next occurrence use the current definition. A temporary problem, an
uncertain answer, and a project that is paused or has reached a limit of its
background work leave the occurrence waiting, which holds back the next one. A
requested run ends with any refusal, because it was asked for now. Do not create
a replacement command to recover an uncertain one.

## Development

See the [operation reference](package/io.github.tangerg.flame/contracts/API_REFERENCE.md),
[model Tools](backend/schedule.go) and [schedule rules](internal/schedule).
Change the [contract source](contractgen) and run `make generate` for schema
changes. Use the
[shared build workflow](../README.md#build-a-distribution).
