# Task worktrees

The workspace dock presents worktree creation, handoff preview, staging in the
original checkout and worktree release. Open a task to continue the newest
session in its folder or start one there.

Handoff shows the task checkout, destination HEAD and the files in the accepted
preview. Open a file in the shared unified or split reader. The file list identifies
binary changes. Staging uses the preview's digest. A rejected stale
preview requires a fresh read, and an oversized patch is refused by the Runtime.

The Runtime owns the worktree record, Git writes and receipts. The panel reads
the catalog after subscribing to its changes. Create, apply and release all
recover the exact original command through the Runtime client's durable journal.
Withdrawing the component cancels its observations. The journal retains an
unresolved dispatched command for the next panel opened against the same store.
