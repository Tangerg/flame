# ACP sessions

Enable the `flame.acp` plugin to open the **ACP sessions** workspace view. The
OpenCode profile uses the absolute executable in the plugin settings or the
OpenCode on the Runtime's PATH. Each agent uses its own provider configuration
on the Runtime machine. It sees the variables of the user's account, but no
key that is set only in the environment of Runtime.

For another ACP agent, install its executable on the Runtime machine and set
the plugin's optional `agents` input. For example, install the pinned Pi
adapter and Pi on the machine, then use the actual absolute executable path.

```sh
npm install -g --save-exact pi-acp@0.0.35 @earendil-works/pi-coding-agent@0.81.1
```

```json
[
  {
    "id": "pi",
    "name": "Pi",
    "executable": "/path/to/pi-acp",
    "nativeName": "pi-acp",
    "registry": "pi-acp",
    "version": "0.0.35"
  }
]
```

Additional profiles can include an `args` array. The Registry version and
native name bind the installed program to its initialize response. Flame
validates the executable and starts it with the approved arguments directly.
A profile and physical working directory identify each live connection. The
machine, agent profile and native identifier identify the stored Session. Its
first binding retains the Runtime workspace ID and executable authority,
including the approved arguments. [ACP Registry](https://agentclientprotocol.com/get-started/registry)

Create and list take a Runtime `locator`. Use `{"kind":"root","rootId":"…"}`
for a selected workspace, including the one saved with a draft. Use
`{"kind":"hostPath","path":"…"}` for a newly entered absolute path. Follow
a list cursor only with the same program and workspace. To start over,
submit the search again. Open a listed Session with the returned `workspaceId`, the
agent profile and the native ID. Reopen a registered Session by its Flame ID
alone. A replacement folder at the same path has a different identity. You
can still read the old history, check a receipt or cancel the original turn.
Reopening, prompting, answering a permission and reading changes require the
original workspace.

The private `acp.db` stores command receipts and each Session’s workspace ID. A database
created without those IDs cannot identify the original folders. With Runtime
stopped, retain the entire previous plugin data directory, including any
SQLite sidecar files. Use a fresh data directory for this release.

The view lists the Sessions opened in Flame, the latest first. **New session**
starts one with its first message, in the folder and with the agent chosen
above the message field. **Open an existing session** lists what the agent
keeps for a folder. Submit a changed folder to see its Sessions. For an
agent without listing, enter the original ID after choosing the agent and
folder. Leaving during an open lets the list update without taking you back
to the Session.
**Chat** shows what was said and done and asks for the permissions the agent
needs. **Changes** shows the uncommitted changes of the folder through the
Runtime's read-only Git projection.

Unsent messages stay on this device when local storage is available. The
first message keeps its agent and folder together. Looking up other Sessions
does not change that destination. Choose another agent if the saved one is
unavailable. Drafts saved without a destination ask for both choices again.
Draft storage accepts message objects only. Copy any old plain-text drafts
before switching versions.

The list marks Sessions with a draft. If a message has no answer yet, you can
write the next one. Checking the result clears only the draft tied to that
command, even after leaving and reopening the Session. Editing the draft
breaks that link, including when you type the same message again.
If the device refuses a write, choose **Retry** before leaving ACP sessions.

The connector starts the agent with the first action that needs it and
negotiates ACP v1 over stdio. It uses `session/load` for replay when advertised
and `session/resume` to reopen an agent that offers resume alone. It stores the
history in private plugin storage and announces its changes, so the view reads
it again instead of polling. Of a history over 1 MiB it keeps the latest part.

A permission request lives as long as the connection that made it. Its answer
stays with the step it was about. Only a terminal stop reason from the original
prompt confirms cancellation. If the process is lost, its running turn becomes
unconfirmed. Reconnect opens the same native Session, and the next message then
goes on from there.

Creation retains the native Session and command receipt together. An agent that
leaves the request unanswered may still have created a Session, so the command
ends as unconfirmed and is never sent again.

To exercise the installed OpenCode with a temporary workspace and a loopback
model fixture, set `FLAME_OPENCODE_NATIVE_EXECUTABLE` to its absolute executable
and run `go test ./runtime/internal/bootstrap -run '^TestOpenCodeHost'` from
the repository workspace. Set `FLAME_PI_ACP_NATIVE_EXECUTABLE` and
`FLAME_PI_NATIVE_EXECUTABLE` to exercise the Registry adapter and Pi with
`go test ./runtime/internal/bootstrap -run '^TestACPRegistry'`.

[OpenCode ACP documentation](https://opencode.ai/docs/cli/acp/)
