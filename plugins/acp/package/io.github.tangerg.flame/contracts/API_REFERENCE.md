# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.acp/agents.v1` | query | installation | List the approved ACP agent profiles on the Runtime machine. |
| `flame.acp/cancel.v1` | command | installation | Request cancellation of the original prompt and await its stop reason. |
| `flame.acp/create.v1` | command | installation | Create one native ACP session and retain its original acknowledgement. |
| `flame.acp/fork.v1` | command | installation | Fork the native session when the agent advertises the capability. |
| `flame.acp/get.v1` | query | installation | Read the captured session, progress, permissions and turn settlement. |
| `flame.acp/list.v1` | query | installation | List native sessions in the canonical workspace. |
| `flame.acp/open.v1` | command | installation | Restore the original native session through an advertised ACP operation. |
| `flame.acp/permission.v1` | command | installation | Select an option from the original pending permission. |
| `flame.acp/prompt.v1` | command | installation | Accept one prompt for the bound native session. |

Capability `flame.acp.v1` exposes the declared methods. Required backend protocol: `io.github.tangerg.frame/portable/1`.

`capability.generated.json` preserves the canonical callable contract; `schema.json` and the method references are presentation projections.
