# `flame.external-mcp.v3`

Contract digest: `e0f467b4d7e2fb9f5c7b11910079150b44cf8196f89b666843a8352d57e7b410`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.external-mcp/attempt.v3` | query | installation | Read a retained external authorization attempt. |
| `flame.external-mcp/authorize.v3` | command | installation | Begin an authorization attempt against the current enabled entry. |
| `flame.external-mcp/change.v3` | command | installation | Compare and change one external directory entry. |
| `flame.external-mcp/list.v3` | query | installation | List external servers and their opaque host launch grants. |
| `flame.external-mcp/recover.v3` | command | installation | Mark interrupted attempts from earlier Runtime connection epochs as unconfirmed. |
| `flame.external-mcp/settle.v3` | command | installation | Record the original authorization attempt's terminal result. |
