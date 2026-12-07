# Task worktrees

The workspace dock presents worktree creation, handoff preview, staging in the
original checkout and worktree release. Open a task to continue the newest
session in its folder or start one there.

The catalog defaults to the Runtime-resolved checkout, or to the recorded
source when the session is inside a task worktree. The scope control can show
every worktree in the Runtime or filter by its recorded source checkout.
Creation keeps its own source field. Each row shows the task checkout and
its source path.

`workspaces.tasks.list` accepts either the current `workspace` or an exact
catalog `source`. Omit both to list all tasks. The response provides the
recorded source choices and the source applied to the list. Runtime checks
live checkout availability for the tasks in that selection.

Handoff shows the task checkout, destination HEAD and the files in the accepted
preview. Open a file in the shared unified or split reader. The file list identifies
binary changes. Staging uses the preview's digest. A rejected stale
preview requires a fresh read, and an oversized patch is refused by the Runtime.

The Runtime owns the worktree record, Git writes and receipts. The panel reads
the catalog after subscribing to its changes. Create, apply and release all
recover the exact original command through the Runtime client's durable journal.
Withdrawing the component cancels its observations. The journal retains an
unresolved dispatched command for the next panel opened against the same store.
