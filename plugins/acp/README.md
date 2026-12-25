# ACP sessions

Enable the `flame.acp` plugin to open the **ACP sessions** workspace view. The
OpenCode profile uses the absolute executable in the plugin settings or the
OpenCode on the Runtime's PATH. Each agent uses its own provider configuration
on the Runtime machine.

For another ACP agent, install its executable on the Runtime machine and set
the plugin's optional `agents` input. For example, install the pinned Pi
adapter and Pi on the machine, then use the actual absolute executable path.

```sh
npm install -g --save-exact pi-acp@0.0.35 @earendil-works/pi-coding-agent@0.81.0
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
first binding retains the physical workspace and executable authority,
including the approved arguments. Reopening requires that original binding. [ACP Registry](https://agentclientprotocol.com/get-started/registry)

The view lists the Sessions opened in Flame, the latest first. **New session**
starts one with its first message, in the folder and with the agent chosen
above the message field. **Open an existing session** lists what the agent
keeps for a folder. For an agent without listing, enter the original ID.
**Chat** shows what was said and done and asks for the permissions the agent
needs. **Changes** shows the uncommitted changes of the folder through the
Runtime's read-only Git projection.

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

Creation retains the native Session and command receipt together.
Recover a pending command using its original
installation release and contract.

To exercise the installed OpenCode with a temporary workspace and a loopback
model fixture, set `FLAME_OPENCODE_NATIVE_EXECUTABLE` to its absolute executable
and run `go test ./runtime/internal/bootstrap -run '^TestOpenCodeHost'` from
the repository workspace. Set `FLAME_PI_ACP_NATIVE_EXECUTABLE` and
`FLAME_PI_NATIVE_EXECUTABLE` to exercise the Registry adapter and Pi with
`go test ./runtime/internal/bootstrap -run '^TestACPRegistry'`.

The ACP installation stores its session and command evidence in `acp.db`.
Complete pending native commands with the original installation and keep its data
directory with that deployment. Use a fresh private data directory for this
release's native Session identities and storage schema.

[OpenCode ACP documentation](https://opencode.ai/docs/cli/acp/)
