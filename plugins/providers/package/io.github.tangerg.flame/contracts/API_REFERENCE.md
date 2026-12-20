# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.model-provider/call.v1` | command | installation | Execute one original provider exchange using the captured client and preserve its complete outcome. |
| `flame.model-provider/close.v1` | command | installation | Retire the captured client after its accepted calls have joined. |
| `flame.model-provider/count.v1` | command | installation | Count the complete request using the same captured provider instance, only when that capability was advertised. |
| `flame.model-provider/embed.v1` | command | installation | Execute one original embedding exchange and preserve the complete provider response. |
| `flame.model-provider/open-chat.v1` | command | installation | Capture one immutable provider client shared by chat, streaming and optional token counting. |
| `flame.model-provider/open-embedding.v1` | command | installation | Capture an immutable embedding client and its vector-space identity. |
| `flame.model-provider/profiles.v1` | query | installation | Read policies and published model facts for the requested providers hosted by this adapter. |
| `flame.model-provider/remote-models.v1` | query | installation | Read model identities from the exact configured provider endpoint. |
| `flame.model-provider/reopen-chat.v1` | command | installation | Reconstruct a fresh client from the original confirmed open receipt, without reading current credentials or authorizing generation. |
| `flame.model-provider/stream.v1` | command | installation | Stream the original provider deltas and bind their complete response to the final receipt. Stream chunks: schema.json#/$defs/StreamV1Chunk; final result: schema.json#/$defs/StreamV1Output. |
| `flame.model-provider/verify.v1` | query | installation | Prove the exact configured connection authenticates with its provider. |

Capability `flame.model-provider.v1` exposes the declared methods. The published contract digest is `349814b5ae26aad8e22fc5c86f4a0e8d8bc35d7172e34a72a19e0342a8c6d443`.

`capability.generated.json` preserves the published descriptor. `schema.json` and the method references are presentation projections.
