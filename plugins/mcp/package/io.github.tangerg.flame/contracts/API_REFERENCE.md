# `flame.external-mcp.v3`

Contract digest: `a81dc6c12acb63113de05042638ae287b646670b85f0be7586d9721e3eca2072`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.external-mcp/attempt.v3` | query | installation | Read a retained external authorization attempt. |
| `flame.external-mcp/authorize.v3` | command | installation | Begin an authorization attempt against the current enabled entry. |
| `flame.external-mcp/change.v3` | command | installation | Compare and change one external directory entry. |
| `flame.external-mcp/list.v3` | query | installation | List external servers and their opaque host launch grants. |
| `flame.external-mcp/recover.v3` | command | installation | Mark interrupted attempts from earlier Runtime connection epochs as unconfirmed. |
| `flame.external-mcp/settle.v3` | command | installation | Record the original authorization attempt's terminal result. |
