# File browser

Enable `flame.file-browser` to open **Files** in the Workspace dock. Runtime
determines which paths are visible, their order and their Git status.
Load more under a folder to append its next page.

- Press Right to expand a folder, Down to visit its first child and Left
  to collapse it.
- Type in **Filter files** to search every visible path of the directory, not
  only the open folders. Down moves from the field into the results, and Escape
  clears it.
- A mark at the end of a row is the file's Git status, and a dot is a folder
  holding changes. Hover or focus the row to read the status in words, which
  tells untracked files from staged additions, and a shortened name to read
  the full path or a rename's original path.
- Open a file to read it beside the tree. The tree stays in place, so another
  file is one click away, and the reader's toolbar hides it when the text needs
  the room. A right click reveals an entry in the system file manager where
  available. The workbench handles these actions. Disabling the
  [tree](component/tree.tsx) leaves previews from conversations and Tools available.
