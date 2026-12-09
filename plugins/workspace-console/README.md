# Workspace Console

This first-party package adds **Terminal** and **Browser** to the Dock of the
active Flame Session. Its backend runs on the same machine as the graphical
client. Enable the included installation under Plugins, open a Session with a
workspace, and choose either view from the Dock's add menu.

The terminal starts the Runtime account's interactive shell on a real
pseudoterminal in the captured workspace or worktree. The browser starts Chrome
or Chromium in a disposable profile and sends the rendered viewport to the Dock.
Open HTTP or HTTPS addresses, including a development server on localhost.
Use its address bar, back, forward and reload, and interact with the visible
page by clicking, scrolling, typing or pasting. On macOS the backend discovers
the standard Google Chrome app location. On Linux it looks for a browser on
PATH. Set the optional `chrome` installation input to an absolute executable
path to select a different Chrome or Chromium install.

The same Session retains each view and its live process when a Dock tab is
hidden or the Dock is collapsed. Closing a tab or retiring its Session capture
ends the local channel and releases its process and any temporary browser
profile. A connection failure ends that surface and leaves an explicit error.
Each Session has one terminal and one browser surface.

Choose **Share with AI** in either open view to create an opaque live reference
and add it to the current Composer draft. Send the draft with the task. The
Agent tool `workspace_console_read_terminal` reads a bounded output tail;
`workspace_console_read_browser_page` reads the current page's URL, title and
visible text. Each tool checks the share, captured Project and physical workspace.
Stop sharing or close the view to revoke the original reference. Any content
already returned to a Run remains subject to its ordinary history policy. These
tools have read-only access. Agent commands still run through Flame's Shell tool.

An authenticated human capability call prepares a one-time, expiring channel
address for the graphical origin on this machine. The channel is bound to
loopback and validates that origin before accepting a connection. Interactive
input and frames travel over that channel without becoming Runtime commands or
plugin receipts. The Chrome control pipe is inherited only by the child;
rendered websites run in that disposable browser profile. Browser downloads
are refused. Terminal subprocesses use the Runtime account's ordinary OS
permissions. The plugin is disabled in a fresh default installation.

Build the portable release through [the first-party package builder](../README.md).
Publish contract and component projections with the repository's standard
generation and build commands.
