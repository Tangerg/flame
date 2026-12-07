# Desktop UI polish

Use the [design specification](DESIGN.md) for visual decisions and the [Web
architecture](ARCHITECTURE.md) to locate the owner. Follow the [development
workflow](../../DEVELOPMENT.md) in a dedicated worktree and preserve edits in
other checkouts.

1. Reproduce a task in the [UI Lab](lab/README.md). Record the scene and the
   starting state. Follow the main action through inspection and return.
2. Verify the same path in [Wails](../desktop/README.md). Check keyboard focus,
   the selected item, scroll position, and any unsent draft through entry and
   return. For visual changes, inspect both themes and the relevant viewport,
   zoom, accent, or motion preference.
3. Exercise the ordinary product entry against isolated Runtime data when the
   change touches startup, installation, persistence, or command delivery.
   Rebuild affected shared packages and installed component resources first.
   Quit the verification app and stop its disposable Runtime and workers
   once the check finishes. Remove its temporary bundle, Runtime profile,
   and app caches.
4. Run the relevant module checks. Record the repro, decision, and verification
   in the commit. Update the owning documentation when a lasting rule changes.
   Keep only captures needed to support the change in task-local storage.

Review edges and elevation against the [shared boundary roles](DESIGN.md#boundary-roles).
Compare the computed tokens and painted result across hover, selection, focus,
scrolling, and resize. Use the same scene and appearance settings for comparisons.
