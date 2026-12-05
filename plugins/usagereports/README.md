# Saved usage reports

`flame.usagereports` owns a private, immutable archive of daily and weekly core
accounting responses. Its workspace component saves, lists, reads and removes
reports through the same declared typed contribution. It exposes no model Tool.

Core owns endpoint evidence, pricing, coverage and every total. A newly admitted
capture calls the public `GetUsageSummary` callback with a one-day or seven-day
relative period. Core returns the actual UTC observation time and lower bound
from its one clock reading. The archive copies that response without deriving
totals, filling missing values or changing unknown prices into zero. These are
rolling periods over retained evidence, not calendar-day settlement. Observation
time describes the core query; it is not a transaction cutoff for later writes.

The backend stores reports and original command receipts in `PLUGIN_DATA/reports.db`.
A capture command admits its original identity before the callback. Publication
and settlement share one private transaction. A failed accounting read settles
the original command before publication. Once a process opens the archive
exclusively, a capture still awaiting settlement has committed no report.
The archive records an `interrupted` receipt under the original command before
admitting new work. Another observation requires a new command. Capture receipts
retain report headers. Reports remain saved until explicitly removed, and
removal deletes their saved accounting payload.

Each accepted command has its own immutable report ID. Replaying a capture after
removal cannot recreate that report, and an old removal cannot target a later
capture. A deletion receipt contains the exact removed report ID. Recovery
closes that report if it is open before refreshing the catalog. [Archive policy](contracts/limits.ts) owns the report count and canonical
accounting byte limits; admission and component feedback consume that same policy.
Full archives refuse new captures until a report is explicitly removed. Stored
data that fails identity or summary validation is an error, never an empty
archive or a newly calculated replacement.

The component uses public SDK queries and original-command recovery. It cancels
retired reads, retains the last accepted report after a read failure, and displays
wide integers and exact JSON numbers without rounding them through JavaScript
`number`. Usage coverage distinguishes an omitted zero from an unobserved
token total. Optional prices preserve the recorded value or its absence. Numeric
amounts keep up to six unpadded decimal places, except that a nonzero amount
below 0.000001 shows up to six significant digits; exact literals keep their text.
Daily attempt copy selects its locale plural form from the saved count, which is
still displayed exactly. The daily breakdown is offered only when the saved
report has daily rows.
The report overview uses the accepted snapshot for both scope and totals. It
leads with cost and input and output tokens, then identifies usage and pricing
coverage. Accounting details show the capture bounds and source counts.

A display-locale change preserves the mounted component's pending reads and
action observations. Back and a replacement read retire the previous report
read; unmounting or retirement of the captured component signal ends local
observation. Accepted commands keep their original Runtime identity and recovery
path.

Escape inside an open report follows Back to archive, including the saved
scroll position and the original row's focus. The deletion dialog and focused
tooltips handle their own Escape first. The archive list follows the workspace
return path.

Action feedback uses the current display locale, including after settlement.
Archive rows display the period and localized interval from the accepted
header's lower bound and capture time. The reader, deletion confirmation and
saved feedback still use the capture time. All share the same precision rule:
reports of the same period with matching displayed minutes include seconds;
reports also matching at that precision include the distinguishing ID suffix
or the full ID if the suffix matches. The archive does not open each report
to obtain usage totals. Exact report identity shows the original ID and UTC
bounds. Original error text appears as supplied.

The archive admits one action before issuing any command. The initiating
control names the waiting action, keeps keyboard focus and refuses repeated
activation. Save stays unavailable while any original command outcome is
unresolved; a known refusal restores it. An accepted capture or original check
opens the saved report; otherwise a confirmed check or retirement that removes
its recovery control returns focus to Save or the open report's actions. Both
happen only while the initiating control still owns focus.

The installed terminal view lists saved report headers, opens an exact report, captures a daily or weekly report and confirms deletion before changing the archive. The GUI and terminal consume the same list method and report identity.

Regenerate the typed contribution after changing its methods:

```sh
make generate
```

The published source is `contracts/capability.json`. Go consumer codecs and the
TypeScript implementation bind that exact descriptor; old schema definition
names remain opaque contract data. The backend uses `@flame/backend-sdk` and
the distribution's selected Node companion, with `node:sqlite` as the private
archive owner. Exclusive SQLite ownership spans the process lifetime;
transactions never span host I/O. There is no replacement Go executable.
The backend SDK owns transaction admission and fences the connection after an
unconfirmed rollback, including reads and receipt lookup until reopening.

Build a portable package with the ordinary first-party builder:

```sh
node tooling/plugins/build-packages.mjs --plugin usagereports --output /absolute/new/packages
node tooling/plugins/build-author-kit.mjs --plugin usagereports --output /absolute/new/author --offline
```

The exported full-stack project has its own lock, packed SDKs and prebuilt
development tools. Its generate/typecheck/test/build/package commands require
no Go source or compiler. Runtime installation executes no build or npm install.

This pre-release cutover requires fresh private archive data. The previous Go
archive and installation remain for the original binary; the Node owner refuses
their different schema instead of converting or guessing at receipts.

For cutover, stop the previous Runtime and retain its complete distribution and
original `FLAME_HOME` unchanged. Launch the new complete Runtime distribution
with a new absolute `FLAME_HOME` directory; its fresh catalog creates a new
private archive. Do not copy the former `reports.db` or receipts into it. Inspect
historical archives with the matching previous distribution and original home.

Build and install the complete package. Reinstall and
select the new package digest when its declaration or component changes.
