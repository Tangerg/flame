# `flame.acp.v1`

Contract digest: `4d52cb2efe0fc944bbd3003dce5eba75e24d788d6e8e21a635f33000cb1e1133`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.acp/agents.v1` | query | installation | List the approved ACP agent profiles on the Runtime machine. |
| `flame.acp/cancel.v1` | command | installation | Request cancellation of the original prompt and await its stop reason. |
| `flame.acp/create.v1` | command | installation | Create one native ACP session and accept its first prompt. |
| `flame.acp/get.v1` | query | installation | Read the captured session, its history, permissions and turn settlement. |
| `flame.acp/list.v1` | query | installation | Ask an agent for its native sessions in the canonical workspace. |
| `flame.acp/open.v1` | command | installation | Restore the original native session through an advertised ACP operation. |
| `flame.acp/permission.v1` | command | installation | Select an option from the original pending permission. |
| `flame.acp/prompt.v1` | command | installation | Accept one prompt for the bound native session. |
| `flame.acp/registered.v1` | query | installation | List the sessions that were created or opened here, the latest first, without starting an agent. |
