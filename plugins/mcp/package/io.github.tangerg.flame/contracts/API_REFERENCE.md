# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.external-mcp/attempt.v3` | query | installation | Read a retained external authorization attempt. |
| `flame.external-mcp/authorize.v3` | command | installation | Begin an authorization attempt against the current enabled entry. |
| `flame.external-mcp/change.v3` | command | installation | Compare and change one external directory entry. |
| `flame.external-mcp/list.v3` | query | installation | List external servers and their opaque host launch grants. |
| `flame.external-mcp/recover.v3` | command | installation | Mark interrupted attempts from earlier Runtime connection epochs as unconfirmed. |
| `flame.external-mcp/retire-authorization-start.v3` | command | installation | Return the original authorization start decision or retire the command before it can accept an attempt. |
| `flame.external-mcp/settle.v3` | command | installation | Record the original authorization attempt's terminal result. |

Capability `flame.external-mcp.v3` exposes the declared methods. The published contract digest is `7854fe852048ffc6e2b8d5d1d69c2e4eb41e8f17279df4bcd17c313a55d40bd7`.

`capability.generated.json` preserves the published descriptor. `schema.json` and the method references are presentation projections.
