# Session search

`flame.session-search` searches the Runtime Session catalog and opens the
selected Session through the workbench. Enable the package to add the separate
Search sessions action to the command palette. The host owns the default Mod+K
binding for Search workbench.

The package presents a Session-only query from Runtime's catalog. The workbench
owns navigation and composer focus. Disabling it withdraws its action and any
assigned shortcut.

Search can combine words from a title and its complete workspace path. Results
that match every word in the title come first. Each result shows its workspace
beneath the title and its last activity on the title line. Sessions with the
same title in one workspace show the time of the activity to the second.
Workspace labels use the shortest distinct path suffix across the loaded
catalog. A task folder shows its worktree code, extended when two codes
would match. Both the label and the full path are searchable. The full path
is available on the label.

The catalog is followed only while the search is open. A search opened again
shows the last complete list until it has been read anew. If that fails, the
list stays, says so, and can be read again without losing the query. A chosen
Session that cannot be opened brings the search back with its name and the
reason. Keep the query and page, leaving out a session known to be missing.
Each page holds up to twenty matches. Changing pages returns focus to the
query. A new query starts on the first page.
