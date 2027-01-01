# Workspace Console

This first-party package adds **Terminal** and **Browser** to the Dock of the
active Flame Session, and lets the agent work with programs in
[terminals of its own](#terminals-of-the-agent). Its backend runs on the same
machine as the graphical client. Enable the included installation under
Plugins, open a Session with a workspace, and choose either view from the
Dock's add menu.

The terminal starts the Runtime account's interactive shell on a real
pseudoterminal in the captured workspace or worktree.

Enter an HTTP or HTTPS address, or a local address such as `localhost:3000`,
and press Return. You can also start with a blank page. Edit a link from
Terminal before opening it. On a local macOS Desktop, the arrow next to **Open WebKit**
also offers Chrome. Stop the view to switch engines. The last engine used
remains the default while the tab stays open.

**Open WebKit** creates an isolated native view.
It supports normal text input and selection, in-page search, screenshots and
Command+L to return to the address bar. It never shares live page data.
**Open Chrome** starts Chrome or Chromium in a disposable profile and sends
the rendered viewport to the Dock. The page uses a private browsing context
so its cookies live only as long as the view. Each engine has its own history
and login. If a page fails to load, correct the address or choose **Retry**.
Use its address bar, back, forward and reload, and interact with the visible
page by hovering, dragging, scrolling, typing or pasting. Shift+Escape returns
focus to the address bar. Use **Pick element** for an element's text, label,
role, geometry and computed styles. Expand **Original JSON** to inspect the
exact element data. Preview a selection, the displayed frame or up to 24
recent page warnings and failures before adding it to a message.
Screenshots open fitted to the window. Zoom or pan to inspect them before
attaching the original image to a draft. Text previews omit query
and fragment from the page address. Page content and console messages may
still contain sensitive information. Inspect the preview before attaching it.

On macOS the backend discovers
the standard Google Chrome app location. On Linux it looks for a browser on
PATH. Set the optional `chrome` installation input to an absolute executable
path to select a different Chrome or Chromium install.

A WebSocket handshake claims the ticket. The first message must be `ready` or
an error. The component's opening deadline covers starting the process and
preparing the surface. Only a ready terminal of your own supplies a resume
token.

The Dock retains hidden views. **Open terminal** starts the first shell.
Each new terminal has its own PTY. Use the menu next to the tabs to rename
or close the selected tab. Use the menu in a pane to change its text size,
detach or stop its process. Splitting shows two terminals side by side or one
above the other. When the tabs no longer fit, **All terminals** lists
their full names. Closing a tab selects the other pane in a split or an
adjacent tab in a single pane.
Search the current pane with Command+F or Ctrl+Shift+F.
Enter and Shift+Enter move between matches. Escape returns to the shell.
A terminal can detach and reconnect for one minute
while the view is retained. The process survives a broken socket for the same
interval. Reconnection uses a private in-memory token plus a new ticket and
checks the original Session, origin, Project and physical directory. It does not
restore a closed window. A detached terminal loses its live share immediately.
Explicit stop and normal closure release connected processes. After an
explicit stop or detach, the backend releases the surface or publishes the
detached PTY before completing a normal WebSocket close. A terminal that
exits on its own sends `exit` with the exit code of its program before the
closing handshake. A detached process left without a client expires. Eight
active or detached surfaces fit in one backend.

xterm acknowledges numbered chunks after parsing. The PTY pauses at a full
delivery window. On reconnect the same screen ignores already queued output.
Bash and Zsh startup hooks supply directory and prompt markers. Terminal
output can provide location hints, never permission to read a file or execute
a command. Click a workspace file with a line number or a development URL
to open it in the workbench. Select text, the viewport or the last command
to preview a frozen reference before adding it to the current Composer.
These references remain readable after the view closes. A failed command
marks the tab and can be located in scrollback. **Local URLs** collects
loopback origins from retained output on demand. Choosing one opens the
browser. **Notify on next command finish** requests a single system notification
for the next shell completion marker in this connected pane. It includes
only completion and exit status. Cancel it in the pane. Disconnecting also
cancels it. No command, URL or directory goes into the notification, and no
Run starts.

Choose **Share live output** in Terminal or **Share live page text** in Chrome.
Confirm what the Agent can read to add a live reference to the current draft.
Send the draft with the task. The
Agent tool `workspace_console_read_terminal` reads the screen of that terminal
and, when asked to, lines that scrolled off it;
`workspace_console_read_browser_page` reads the current page's URL, title and
rendered body text, including offscreen text. Main-frame navigation revokes
the grant, including reloads, fragment changes and History API navigation
inside the same document. Each tool checks the share, captured Session, Project and
physical workspace.
Choose **Stop sharing** or close the view to revoke the original reference. Any content
already returned to a Run remains subject to its ordinary history policy.
Sharing lets the agent read. It can never type in your terminal.

## Terminals of the agent

The agent opens a terminal for a program that it works with step by step, such
as a REPL, a debugger, an installer that asks questions or a development
server. The program keeps running after the Run has ended, until the agent or
a person closes the terminal, the Session is deleted or the Runtime stops. A
Session has up to four terminals. When all are taken, a new one replaces the
oldest whose program has ended.

| Tool                               | Effect                                                              |
| ---------------------------------- | ------------------------------------------------------------------- |
| `workspace_console_open_terminal`  | Starts a shell command in the workspace.                            |
| `workspace_console_read_terminal`  | Reads the screen and up to 1,000 of the lines that scrolled off it. |
| `workspace_console_write_terminal` | Types text, then presses keys such as `enter`, `up` or `ctrl+c`.    |
| `workspace_console_close_terminal` | Ends the program and closes the terminal.                           |

The first three return plain text, the cursor position and the exit code of a
program that has ended. Scrollback includes link labels. A wait searches the last
64 KiB of plain text written since the agent last typed. It can match a word
across color changes. Window titles and link destinations never enter this
window. Without a search string, opening or typing waits for the screen to
settle. A read returns immediately unless asked to wait.

Every call follows the approval mode and the Tool rules of the Session, so a
person can change what the agent types before it reaches the program.

The Dock shows the terminals of the agent as tabs beside your own. You see the
screen that the agent works with and can type at any time, for instance a
password that the agent should not learn. What a program does not show, the
agent cannot read. Once you have typed, the agent has to read the screen before
it can type again. Canceling a read while it waits for output leaves your input
unread. The program takes the size of the window in which somebody last clicked
or typed. Closing a tab ends the program. Closing the window does not.

The terminal client lists these terminals with `/agent-terminals` and closes
them with `/agent-terminals close <id>`. Watching them and typing in them needs
a graphical client.

A program runs with the ordinary permissions of the Runtime account, as in your
own terminal. The sandbox of Flame's Shell tool does not apply to it. A task
that works in an isolated copy of the workspace cannot open a terminal, because
the program would outlive the copy.

## Channel

An authenticated human capability call prepares a one-time, expiring channel
address for the graphical origin on this machine. Issuance resolves the Session
and its current Project and physical workspace through Runtime. Tickets expire
after 30 seconds. The channel is bound to
loopback and validates that origin before accepting a connection. It requires
a JSON text `open` within ten seconds. A rejected packet reports a local
`code` and `message`. The client never replays input. What a person
types and the frames travel over that channel without becoming Runtime commands
or plugin receipts. The Chrome control pipe is inherited only by the child;
rendered websites run in that disposable browser profile. Browser downloads
are refused. Terminal subprocesses use the Runtime account's ordinary OS
permissions. The plugin is disabled in a fresh default installation.

Build the portable release through [the first-party package builder](../README.md).
Publish contract and component projections with the repository's standard
generation and build commands.
