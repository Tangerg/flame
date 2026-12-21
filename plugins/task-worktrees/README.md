# Task worktrees

The workspace dock presents worktree creation, handoff preview, staging in the
original checkout and worktree release. Open a task to continue the newest
session in its folder or start one there.

The panel binds to its captured workspace. Its declaration requests the
task catalog access profile. This replaces the usual workspace methods.
The Runtime permits task discovery across authorized checkouts, explicit
source resolution, checkout metadata and task operations. Session listing
and creation require a ready, registered task workspace. The grant cannot
read files, open an arbitrary Session, edit a provider or watch other topics.
A nested component inherits these limits. Choose a workspace before opening
the panel.

The catalog defaults to the Runtime-resolved checkout, or to the recorded
source when the session is inside a task worktree. The scope control can show
every worktree in the Runtime or filter by its recorded source checkout.
The current repository remains available after switching scope, including
when it contains no task worktrees. Creation keeps its own source field.
Each row names the source and task directories. Handoff and release are in
the row's action menu.

`tasks.list` pages trees by `sourceId`, `workspaceId` and `taskId`. Filters
are exact and intersect. `sources` contains the recorded source workspaces.
The SDK resolves the current source and follows catalog pages. A released
tree remains addressable by ID and is absent from the active list.

`tasks.create` pins the source ID, checkout revision and requested base.
Setup runs only with an eligible caller and available local sandbox. A
preparing checkout is visible but unavailable. Inspect setup output blocks,
exit code and launch failure separately.

Handoff shows the task checkout and its base commit, the destination HEAD and
the files in the accepted preview. Open a file in the shared unified or split
reader. The filename and actions stay above the scrolling patch. Returning
from a file focuses its row. The file list identifies binary changes.

The open handoff retains its file, layout and scroll position for the Session
and directory during the component's lifetime. Returning reads the preview
again and restores that position only when its digest matches. A changed
preview requires an explicit refresh before staging. `tasks.previewHandoff` binds a tree version and its destination. Read the
patch from its verified content reference. `tasks.handoff` submits the exact
preview and digest. A committed handoff returns the new ready version.
`tasks.release` requires the current version and rejects active references
or unhandled local files. Unconfirmed Git operations fence further writes.

The Runtime owns the worktree record, Git writes and receipts. The panel reads
the catalog after subscribing to its changes. Create, apply and release all
recover the exact original command through the Runtime client's durable journal.
Withdrawing the component cancels its observations. The journal retains an
unresolved dispatched command for the next panel opened against the same store.
