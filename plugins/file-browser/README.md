# File browser

`flame.file-browser` contributes the Files workspace view. It presents the
captured workspace directory, pagination, working-tree changes and file actions.
The tree uses Runtime file statuses, including distinct labels for untracked
files and files added to the index.
Runtime authorizes the files it lists. The workbench opens the raw preview and
owns native reveal, navigation and focus.

The tree follows Runtime directory order. Later pages extend the visible list
without inserting earlier names above it.
Right opens a focused folder on its first visit. Down moves to its first
available child, and Left folds the folder again. A branch shows its loading
or empty result, read error or manual continuation beneath the folder.
File icons, names, and localized working-tree states share one line. Long names
keep their extension visible when space permits. Hover or keyboard focus reveals
shortened text and the original path of a renamed file. The accessible row
retains the full name and working-tree details.

Install and enable the package to display Files in the Workspace dock.
Disabling the package withdraws the browser. File references in conversations
and tools still open the workbench's original file preview.
