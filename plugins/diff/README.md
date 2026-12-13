# Workspace Diff

The optional workspace component calls canonical `workspace.diff.get` through the
public SDK. Host supplies an immutable workspace reference and file-focus revision;
Runtime owns confinement, Git baselines and read bounds. The package has no backend
process, private application import, HTML carrier or own callable contribution.

Comparison mode, file selection, layout and filters are presentation state retained
for the captured Session and directory during the admitted component lifetime.
A new explicit file focus starts from the working-tree comparison. Returning to
a Session reads Git again before restoring the position. Returning and refreshing
both compare the accepted baseline and exact file patch. The same version keeps
its scroll offset, including when another file changed. A changed patch returns
the reader to the top and leaves a status while that file is open. When the
selected file is no longer in the comparison, the overview reports its absence.
Switching comparison cancels the prior read. Failed reads retain the accepted
snapshot and label its actual comparison. Renames, binary evidence and partial
reads retain their canonical meaning. File rows and the reader heading render
the Runtime file status through the package catalogs. The accepted read keeps
its wire values. Host
target/focus replacement retires the render instance and joins SDK I/O.

The general entry starts at a changed-file overview with aggregate text counts.
The changes row in the session summary opens that overview and provides a return
to the summary. While visible, it reads the bounded working-tree comparison and
reports how many previewable files remain in the current Session. A failed or
truncated read leaves the changes row's file count and line totals available.
The reader and summary share viewed versions for the admitted release and
Runtime. The Workspace diff catalogue entry opens a side preview with an
explicit full-width control. Branch changes remain available when the working
tree is clean.
The file overview can show only pending previewable files. The path search
still applies, and changes to a viewed patch put that file back in the list.
Marking the open file viewed keeps its reader in place. The file arrows
step among the remaining matches.
A file-specific entry passes its normalized path to Runtime instead of searching
a workspace-wide slice. Its independent Files command requests the workspace
overview, retaining the current comparison. Web requests only `format: "visual"`.
Runtime captures its baseline, bounded patch and authoritative manifest in one read.
The manifest owns status, rename provenance, binary evidence and known counts;
Pierre only renders the accepted patch. No second rows, raw or changes request
supplements that snapshot. File and row budgets select complete files through
Runtime's existing parser, under the byte safety bound. Responses publish the
actual budgets and truncation. An empty truncated manifest means no complete file
fit. The overview copies the text patches from its accepted comparison, including
files hidden by the local filter. The reader copies the selected file's patch.
Both use original headers and EOF markers from the accepted snapshot. A bounded
or partly uncopyable comparison labels the bulk action as copying included text
patches. Visual binary markers and files with non-UTF-8 patches are unavailable
for copying. CLI retains complete raw and bounded rows for its own consumers.

The package parses each complete Git file patch through public `@pierre/diffs`
`processFile`, with explicit errors and line matching disabled, and checks it
against the manifest. Parse failures retain the prior accepted read and surface
the failure. Missing context remains missing; no reconstructed full files or
expand-to-full-source requests are supplied.
The host renders the accepted file patch through the shared `@flame/ui`
`DiffBody` slot. The package bundles no highlighter, worker or theme: the host's
Pierre renderer, its single worker pool and its reader labels serve code and
diffs alike, and a host without that slot shows the literal patch. The bounded
current-file workload renders without virtualization, so native selection covers
every presented line without a second hidden DOM. The host reader handles Select
All and projects the native composed range into parsed source lines for clipboard
text. Gutters and EOF labels are excluded; partial UTF-16 offsets, blank lines,
CRLF and the final source newline are preserved. When a selection crosses the EOF
of one side into the other, the displayed rows remain separated. Split-layout
selection follows the selected physical columns. The file copy action uses the
entire accepted patch for that file in either layout. Native composed-range
support is part of the shared Chrome 137 / Safari 26 browser floor.

File rows navigate to one reader, with line counts beside the trailing chevron.
The comparison and refresh controls sit beside the file filter when the accepted
read includes files and the groups fit. A filter miss retains the query and
Clear action. An empty accepted read presents either the comparison's
empty state or the read-limit message according to its truncation flag.
In the reader, the file heading shares the code's leading edge. The filename
and directory stay on one line with line totals at the trailing edge. File
navigation and patch actions use a separate persistent toolbar, so changing
between root and nested paths keeps the controls and code start steady. The
reader and its toolbar use the available pane width with the shared gutters
in Dock and full-width presentations. The toolbar groups can wrap in less
space. The accepted baseline starts the scrolling body and expands to the
comparison details. The same viewport owns the file overview and the reader's
vertical movement, while Pierre owns horizontal panning within a file.
The localized wrap action beside the layout selector uses the shared page-wide
code preference in unified and split layouts. A text patch with only metadata,
such as a rename, is also copyable.
The file reader groups the accepted comparison and short baseline in the
leading details control. The overview shows the requested mode in its Comparison
control and keeps the accepted mode next to it when a different comparison
remains on screen. Comparison details
holds the workspace path, the real baseline and the read time. Read time records
when the client accepted the response. During a pending or failed request,
the accepted comparison and details stay with the content they describe.
On the connected native Runtime, the comparison details can open Terminal at
the displayed working directory. Returning to Flame refreshes the current
comparison through its existing read path. The launch status describes the
handoff while Runtime reports any changes to Git.
The review action stages feedback for the open Session and directory. Open it
from the file toolbar or the line gutter. The toolbar also accepts a line range
from the keyboard. The unfinished comment and saved notes survive file and
Session navigation during the component lifetime. Each keeps the comparison,
patch and location it was written against. Dismissing the popover retains the
unfinished comment. Discard clears it. Adding saved notes to the captured
Composer draft re-reads each comparison and marks positions whose snapshots no
longer match. The user can attach the original feedback after seeing that
result. Composer owns the resulting draft
reference and its eventual delivery.

The file reader's Viewed checkbox records the exact accepted text patch and
baseline for the captured Session, directory and comparison mode. Opening the
file alone does not mark it. The overview counts previewable files in its
accepted snapshot, including rows hidden by the filter. A changed marked file
returns to the remaining count and shows that it needs another look. Marks
survive navigation for the admitted component lifetime. While the panel is
visible, Runtime file-change notices for its workspace trigger a fresh read.
The subscription opens before the first visible read. If observation fails, the
reader still supports manual Refresh. An accepted manual worktree refresh also
asks Workspace for the complete changes list. A scoped or truncated comparison
cannot supply the full totals. Branch refreshes leave those totals alone.

Display-locale changes reformat labels and dates without changing those accepted
facts, selection, filters or layout. They preserve the original pending read and
issue no request. Read lifetimes follow the captured Runtime, workspace, signal,
tracking collaborator and comparison query. Actual replacement, query changes
and retirement retain their cancellation boundaries.
Failures retain their original cause. Error and RPC detail text stays literal;
a missing or unsupported cause uses the current display locale's fallback.
The first read and failure messages, the reader's accepted comparison and
partial-read notes share a compact group in the scrolling body. Refreshing an
accepted read uses the toolbar feedback without moving the file down. When a
failure leaves an accepted result in view, the toolbar exposes the full cause
on demand beside Refresh. Dismissing the details keeps the reader's position.
The persistent filename and relative directory share one line. The heading
reveals the full path when either label is clipped. The complete
current path and rename provenance remain selectable in the comparison details
for text, binary and metadata-only files. The changed-file filter searches
current and previous paths. Overview rows put a short directory label beside
the filename. A rename shows its state beside the chevron and reveals its
original path on hover or keyboard focus.

Opening a changed-file row focuses its heading. A focused Previous or Next
control keeps focus while the action remains available. At the corresponding
end of the sequence, focus moves to the current file heading. Each new file
starts at the top of the reader. The navigation status gives assistive
technology the file's relative path and current position.

Back and Escape from a list-owned reader restore its filter, scroll position
and current row. A pending workspace read continues, and a failed read keeps
its error and the Files command for an explicit retry.
A focused scoped Files action that retires hands off to Refresh while the
workspace read is pending, including when the scoped result remains visible.
Success continues to the selected row or filter when the accepted overview has
files, or to Refresh when it is empty. Refresh also receives focus if an
accepted empty overview removes the focused filter or file control. Later
outside focus or deliberate blur retires that pending continuation.
Changing or clearing the local filter reveals the beginning of its
results while retaining search focus. A single status exposes the match count,
empty result or restored total to assistive technology. Unchanged filters and
refreshed reads preserve the current reading position. A direct file entry
leaves Escape to the host's source-return owner. Its independent Files command
opens the overview. Layout popups consume their own dismissal first. Refresh
retains the reader when the file remains in the accepted comparison. When that
file is absent, the overview resumes its saved position.
With other files present, the outcome appears beside the filter and the path
appears at the start of the scrolling list. An empty comparison explains the
outcome in the body. Failed reads keep the accepted comparison visibly identified
beside the scope control.
The package remains a read-only current-workspace view, not a stored Tool diff.

The working-tree action's accessible name combines its localized purpose with
the same visible line totals or file count rendered inside the button. Native
labelling references those nodes rather than serializing a second count label.

The generic material key `diff` participates in the existing workspace navigation
consumer. Absent/competing candidates open the catalogue. Disablement/uninstall
withdraws registrations and package resources without changing files, Git history,
recorded Tool results or independent Runs. An evaluated release replacement requires
the normal window reload.

The release build compiles `component/component.tsx`. React/JSX/UI are host-provided
shared modules. Installation admits exact package bytes without executing code.
Existing installations must explicitly select the rebuilt package digest through
the normal resource rollout; rebuilding source does not update an admitted release.
