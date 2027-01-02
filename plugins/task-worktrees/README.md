# Task worktrees

The workspace dock lists task worktrees and creates them. Each worktree opens
as a page with its changes, its setup result and its details. The page
continues the displayed session in the folder or starts its first, stages the
changes in the original checkout and releases the worktree.

The panel binds to its captured workspace. Its declaration requests the
`repositories`, `tasks` and `taskSessions` resources independently.
The Runtime permits task discovery across authorized checkouts, explicit
source resolution, checkout metadata and task operations. Session listing
and creation require a ready, registered task workspace. The grant cannot
read files, open an arbitrary Session, edit a provider or watch other topics.
A nested component inherits these limits. Choose a workspace before opening
the panel.

The catalog defaults to the Runtime-resolved checkout, or to the recorded
source when the session is inside a task worktree. The repository control
appears when another repository has worktrees. It filters by the recorded
source checkout or shows every worktree in the Runtime. The current
repository remains available after switching, including when it contains no
task worktrees.

A row carries the title of the newest session in its folder, since the folder
name is random. The Runtime admits session reads for ready worktrees only, so
the others are named by ID. A state word appears when a worktree is not ready
to use or its setup failed. The row adds the base commit, the last use and,
across repositories, the repository name.

Matching titles use the same short worktree codes as the sidebar. If a
session read fails, the other rows and the worktree's files stay available.
Retry the read on that worktree. Opening uses the displayed session ID. The
host verifies it still belongs to the task, even if another session is now
more recent. If it is gone, refresh before choosing again.

The session catalog puts pinned sessions first. If the first is pinned
and the folder was used more recently, read the newest unpinned session
to name the worktree. When the folder has several sessions, the arrow
beside Open session searches just that folder. Read one page at a time,
in catalog order. Return to the query if the chosen session disappears.

Starting a first session checks the folder again. If another window has
already started one, refresh to see its title. If the reply to creation
is lost, check the original command before opening the resulting session.

Creation opens a dialog whose source field starts at the root of the selected
checkout. An explicit source must be a checkout root, including when starting
from another task worktree.
The reply arrives after setup ends. Closing the dialog leaves the creation
running and the list reports it. The new worktree opens as a page when the
dialog is still there to receive it.

`tasks.list` pages trees by `sourceId`, `workspaceId` and `taskId`. Filters
are exact and intersect. `sources` contains the recorded source workspaces.
Pass the bound `workspaceId` to `readTaskCatalog` independently of the optional
`filter` (`"all"` or `{ sourceId }`). The SDK resolves the current source, including
from a checkout subdirectory, and follows the filtered catalog pages.
A released tree remains addressable by ID and is absent from the active list.

`tasks.create` pins the source ID, checkout revision and requested base.
Setup runs only with an eligible caller and available local sandbox. A
preparing checkout is visible but unavailable. Inspect setup output blocks,
exit code and launch failure separately.

The list, worktree and file share one `RecordPanel`. The worktree names the
destination repository and branch and lists the files in the accepted
preview. `PatchReader` keeps the filename and actions above the scrolling
patch. A narrow view combines the columns until there is room for both
again. Back and Escape return to the file
row, then the worktree row, including a row that appeared after creation.
Staging holds the page open until the command answers.

The Runtime previews and stages only while the original checkout is clean and
still at the base commit. Staged changes make it unclean, so the page reports
the result in place of the file list. The worktree keeps its files. A Run in
either folder also holds staging back. Each refusal states its reason and what
to do about it.

Release asks for confirmation, and the Runtime keeps a worktree that has
sessions, commits or files of its own. Releasing one whose folder is gone
clears its record. A worktree is not available while an operation on it is
under way. The next start of the Runtime finishes an operation that a crash
interrupted.

The open page, its file, layout and scroll position are kept for the Session
and directory during the component's lifetime. Returning reads the preview
again and restores that position only when its digest matches. A changed
preview requires an explicit refresh before staging. `tasks.previewHandoff`
binds a tree version to the clean destination at `target.head`.
A detached destination omits `target.branch`. Read `files` from that response.
The file record names both sides of a rename. A type change has two
ordered `fragments` under one path. They preserve Git's original bytes.
`tasks.handoff` submits the exact preview and digest. A committed handoff
returns the new ready version.
`tasks.release` requires the current version and rejects active references
or unhandled local files. The confirmation keeps the version it opened on.
Another version needs another confirmation. If the list drops the tree
before a reply arrives, the dialog still offers to check the original result.

The Runtime owns the worktree record, Git writes and receipts. The panel reads
the catalog after subscribing to its changes. Create, apply and release all
recover the exact original command through the Runtime client's durable journal.
Withdrawing the component cancels its observations. The journal retains an
unresolved dispatched command for the next panel opened against the same store.
