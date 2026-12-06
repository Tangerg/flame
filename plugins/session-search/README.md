# Session search

`flame.session-search` searches the Runtime Session catalog and opens the
selected Session through the workbench. The package registers the Search
sessions action and the Mod+K shortcut while enabled.

The Work Index places an installed search command in the sidebar. The package
owns the query and presentation. Runtime owns the Session catalog, and the
workbench owns navigation and composer focus. Disabling the package withdraws
its action and shortcut. The Work Index still offers the existing Session list.

Search can combine words from a title and its complete workspace path. Results
that match every word in the title come first. Each result shows its workspace
beneath the title and its last activity on the title line. Sessions with the
same title in one workspace show the activity date and time to the second.
Workspace labels use the shortest distinct path suffix across the loaded
catalog, and the full path is available on the label.
If the catalog cannot be refreshed, the search keeps the last complete list,
names when it was read, and can retry without losing the query. Technical
diagnostics are disclosed separately from the recovery action.
