# Remote agents

`flame.a2a` is an optional installed connector. It discovers configured Agent
Cards and calls A2A JSON-RPC or HTTP+JSON endpoints. Runtime owns installation,
Tool approval, invocation identity, cancellation and recovery. Internal
`delegate_task` remains Runtime-owned.

Configure the private `agents` installation input with a JSON array:

```json
[
  {
    "name": "research",
    "cardUrl": "https://agents.example/research/.well-known/agent-card.json",
    "allowedRpcOrigins": ["https://rpc.example"],
    "description": "Research assistant"
  }
]
```

An Agent Card may redirect only within its configured origin. RPC endpoints must
use that origin or an explicitly configured additional origin; RPC redirects
are refused. URL userinfo is rejected. Query-bearing URLs are private installation
configuration and are never included in connection error messages. The connector
does not negotiate remote authentication; authenticated deployments must supply
an admitted gateway endpoint. No parent process credentials are inherited.
HTTP+JSON requests carry the gateway query from the selected endpoint.
The connector reserves `historyLength` for A2A task status requests.

The `list_agents`, `send_message`, `get_task` and `cancel_task` model Tools, which
the model calls as `a2a_list_agents`, `a2a_send_message`, `a2a_get_task` and
`a2a_cancel_task`, share the same owners as the `remote-agents` contribution.
Send and cancel use durable command receipts. The send receipt retains the
original remote response, and any task binding is committed atomically with it.
Status and cancel accept the original `requestId`; they use its saved endpoint,
task ID and context ID, even after restart or an Agent Card change. A changed installation agent authority refuses that binding.
Remote task status remains a remote fact; the connector does not advance a
second local task state machine.

The connector discovers the Agent Card before it claims a send. A rejected
message, an unconfigured agent, a failed discovery or a cancellation up to that
point refuses the command, and the agent receives nothing. Canceling a request
with no confirmed task is refused the same way. Once the connector claims a
remote operation, its receipt states how the operation ended. A lost response
ends it as unconfirmed, and the same command identity never sends again. Only a
confirmed remote reply establishes the result of remote task cancellation.

Rebuild all consumers and install this package to replace the removed Runtime
`a2a` configuration and `FLAME_A2A_AGENTS` entrypoint. There is no configuration
adapter or old `a2a` Tool source variant. Approval rules now bind the installed
Tool source. This changes the persisted schema; Runtime refuses incompatible data. Start
with a fresh product data directory and preserve the old directory separately.
