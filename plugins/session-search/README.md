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
same title in one workspace show the activity date and time to the second.
Workspace labels use the shortest distinct path suffix across the loaded
catalog, and the full path is available on the label.
If the catalog cannot be refreshed, the search keeps the last complete list,
names when it was read, and can retry without losing the query. Technical
diagnostics are disclosed separately from the recovery action.
