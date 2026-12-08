# Task worktrees

The workspace dock presents worktree creation, handoff preview, staging in the
original checkout and worktree release. Open a task to continue the newest
session in its folder or start one there.

The catalog defaults to the Runtime-resolved checkout, or to the recorded
source when the session is inside a task worktree. The scope control can show
every worktree in the Runtime or filter by its recorded source checkout.
The current repository remains available after switching scope, including
when it contains no task worktrees. Creation keeps its own source field.
Each row names the source and task directories. Handoff and release are in
the row's action menu.

`workspaces.tasks.list` accepts either the current `workspace` or an exact
catalog `source`. Omit both to list all tasks. The response provides the
recorded source choices and the source applied to the list. Runtime checks
live checkout availability for the tasks in that selection. A workspace
outside Git has no matching tasks and still receives the recorded sources.

Handoff shows the task checkout and its base commit, the destination HEAD and
the files in the accepted preview. Open a file in the shared unified or split
reader. The filename and actions stay above the scrolling patch. Returning
from a file focuses its row. The file list identifies binary changes.

The open handoff retains its file, layout and scroll position for the Session
and directory during the component's lifetime. Returning reads the preview
again and restores that position only when its digest matches. A changed
preview requires an explicit refresh before staging. Staging sends the accepted
digest, and the Runtime rejects stale or oversized patches.

The Runtime owns the worktree record, Git writes and receipts. The panel reads
the catalog after subscribing to its changes. Create, apply and release all
recover the exact original command through the Runtime client's durable journal.
Withdrawing the component cancels its observations. The journal retains an
unresolved dispatched command for the next panel opened against the same store.
