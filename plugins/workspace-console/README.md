# Workspace Console

This first-party package adds **Terminal** and **Browser** to the Dock of the
active Flame Session, and lets the agent work with programs in
[terminals of its own](#terminals-of-the-agent). Its backend runs on the same
machine as the graphical client. Enable the included installation under
Plugins, open a Session with a workspace, and choose either view from the
Dock's add menu.

## Terminal

The terminal starts the Runtime account's interactive shell on a real
pseudoterminal in the workspace or worktree of the Session. It belongs to that
Session. What runs in it goes on while the Dock shows something else, another
Session is open or the window is closed, and a view that comes back shows what
was written meanwhile. A terminal ends when somebody closes its tab, when its
shell exits, when the Session is deleted or when the Runtime stops. A shell in
which nobody typed anything ends with its last view.

Opening the view starts the first shell. A Session has up to eight. A tab goes
by the command that runs in it, if the shell tells, and by a number otherwise.
Closing the tab of a running program asks first. Splitting shows two terminals
side by side or one above the other. When the tabs no longer fit, **All
terminals** lists their full names.

Several windows can show the same terminal. It has the size of the window in
which somebody last clicked or typed, and only that window types in it.

Search with Command+F or Ctrl+F. Enter goes up from the newest match and
Shift+Enter down. Escape returns to the shell.

**Add to message** puts the selected text, the last command with its output or
what is on screen into the draft, together with the directory in which it was
written. It stays readable after the terminal is gone.

Bash and Zsh startup hooks mark the directory, the prompt and the commands.
Fish does so by itself. Any program can write the same marks, so they name and
locate things and never permit reading a file or running a command. Click an
address or the path of a workspace file to open it in the workbench. **More
actions** also leads to the last command that failed and to the local addresses
in the output. While a command runs, **Notify when the command finishes** asks
for a single system notification with the exit code. It names no command, page
or directory. Opening another Session or the bell beside the tabs cancels it.

## Browser

Enter an HTTP or HTTPS address, or a local address such as `localhost:3000`,
and press Return. You can also start with a blank page. On a local macOS
Desktop, the arrow next to **Open WebKit** also offers Chrome. Stop the view to
switch engines. The last engine used remains the default while the tab stays
open.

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

## Sharing with the agent

Choose **Share live output** in Terminal or **Share live page text** in Chrome.
Confirm what the Agent can read to add a live reference to the current draft.
Send the draft with the task. The
Agent tool `workspace_console_read_terminal` reads the screen of that terminal
and, when asked to, lines that scrolled off it;
`workspace_console_read_browser_page` reads the current page's URL, title and
rendered body text, including offscreen text. Main-frame navigation revokes
the grant, including reloads, fragment changes and History API navigation
inside the same document. Each tool checks the share and the Session, and a
page also its Project and physical workspace.
Choose **Stop sharing** or close the terminal or the browser to revoke the
original reference. A shared terminal stays shared while nobody looks at it,
and its tab says so. Any content already returned to a Run remains subject to
its ordinary history policy. Sharing lets the agent read. It can never type in
your terminal.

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
and its current Project and physical workspace through Runtime, and a terminal
is only shown in its own Session. Tickets expire after 30 seconds. The channel
is bound to loopback and validates that origin before accepting a connection. A
handshake claims the ticket. Up to 64 views can be connected at once.

The client sends a JSON text `open` with its size within ten seconds. A browser
answers with `ready`. A terminal first answers with what it wrote before, as
numbered `output` for a terminal of the given size, and the first one empties
the client's terminal. `ready` follows, and only from then on does the client
answer what programs ask their terminal. It acknowledges what it has drawn, and
eight pieces may wait for that. The program never waits. A client that falls
more than 1 MiB behind starts over. A terminal whose program ends sends `exit`
with the exit code before the closing handshake.

A rejected packet reports a local `code` and `message`. What a person types and
the frames travel over that channel without becoming Runtime commands or plugin
receipts. The Chrome control pipe is inherited only by the child; rendered
websites run in that disposable browser profile. Browser downloads are refused.
Terminal subprocesses use the Runtime account's ordinary OS permissions. The
plugin is disabled in a fresh default installation.

Build the portable release through [the first-party package builder](../README.md).
Publish contract and component projections with the repository's standard
generation and build commands.
