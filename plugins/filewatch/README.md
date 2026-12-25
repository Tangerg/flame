# File watch

[Build the release](../README.md#build-a-distribution), install it and
enable the background contribution. The workspace view creates, edits and
stops the rule. Paths go one per line. An absolute path counts when it leads
into the workspace. A new rule continues the open Session. An existing one
keeps its own destination until the person moves it here. Below the rule, the
retained observations are listed by day with the state of the Run each one
started and the way to its Session.

## Configure one trigger per installation

1. Use `workspaces.resolve` to choose an available workspace. Capture its
   `id` as `workspaceId` and the canonical `root.hostPath` as `workspace`.
   A replacement at the same path requires a new selection. Supply 1–32
   exact relative paths, a title and instructions. Traversal and symlinks
   cannot take the watch outside that workspace.
2. Select a Provider and Model for new Sessions, with optional reasoning
   effort. To continue work, a human can choose `targetSessionId` for a
   Session in that workspace. The Session supplies its model selection.
3. Send `configure` at the inspected revision. Each change advances it,
   including rearming the same rule. Omit `trigger` to stop future observations.
   Check `status` for the revision actually running and any errors.

See the [published operations](package/io.github.tangerg.flame/contracts/API_REFERENCE.md)
and [contract workflow](../README.md#publishing-plugin-contracts).

## Know what a watch can see

Runtime watches bounded file content, metadata for larger files and immediate
directory entries. Missing paths are watched from the nearest existing parent.
OS notifications can coalesce. Startup takes a fresh baseline, so writes
during downtime cannot be replayed. A failed subscription needs explicit
rearming. A Run that writes watched paths can trigger more work.

A change identifies affected paths. Git invalidation, a broad invalidation or
subscription resync asks the Run to inspect every configured path. Each
observation captures the instructions, rule revision, paths, kind and time.
Runs can read current files through workspace Tools. No file contents are
archived.

## Recover pending work

One part of the [backend](backend/background.go) retains what Runtime observes,
the other starts a Run for it. They meet only in `PLUGIN_DATA/filewatch.db`, so
a slow start does not hold up the watch. Every attempt to start an observation
has the same key. A lost answer is found again instead of starting a second
Run. Restart, reconfiguration, disablement and an update of the plugin preserve
pending work. The database belongs to the Runtime store that it first connected
to. Keep the installation and its data until work settles.

An observation ends once. Its `destination` names the Session and Run that
Runtime started. Check the linked Run for execution status. A `refusal` says why
none will start, such as an unavailable model or a target Session that was
deleted or works in another folder now. Until then the observation is pending. A
busy target Session, a paused project or an unreachable Runtime only delays it.
The `dispatchError` of the status names the reason, unless the Session is just
busy. Use a fresh plugin store for this schema.

The [store](backend/store.go) keeps up to 32 pending observations and 256 in
total. It prunes the oldest ended ones first. At capacity, observation stops
while pending work continues. Use `events` for headers, which name the first
affected path, and `event` for one complete capture.
