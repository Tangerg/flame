# File browser

Enable `flame.file-browser` to open **Files** in the Workspace dock. Runtime
determines which paths are visible, their order and their Git status.
Load more under a folder to append its next page.

- Press Right to expand a folder, Down to visit its first child and Left
  to collapse it.
- Hover or focus a shortened name to read the full path or a rename's
  original path. The tree distinguishes untracked files from staged additions.
- Open a file to preview it or reveal it in the system file manager where
  available. The workbench handles both actions. Disabling the
  [tree](component/tree.tsx) leaves previews from conversations and Tools available.
