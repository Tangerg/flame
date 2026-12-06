# File browser

`flame.file-browser` contributes the Files workspace view. It presents the
captured workspace directory, pagination, working-tree changes and file actions.
Runtime authorizes the files it lists. The workbench opens the raw preview and
owns native reveal, navigation and focus.

Right opens a focused folder on its first visit. Down moves to its first
available child, and Left folds the folder again. A branch shows its loading
or empty result, read error or manual continuation beneath the folder.
File icons and localized working-tree states align with the first line of a
wrapped name. Renamed files show their original path below the current name.

Install and enable the package to display Files in the Workspace dock.
Disabling the package withdraws the browser. File references in conversations
and tools still open the workbench's original file preview.
