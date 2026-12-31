# `flame.model-provider.v1`

Contract digest: `66be6d1db6c7a97f3a383aa4f3e44581101efa739e4e5f69a20977cb1938662e`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.model-provider/count.v1` | query | installation | Count the input tokens of one complete chat request, only for a provider whose profile offers token counting. |
| `flame.model-provider/embed.v1` | command | installation | Execute one embedding exchange and preserve the complete provider response with its vector space. |
| `flame.model-provider/profiles.v1` | query | installation | Read policies and published model facts for the requested providers hosted by this adapter. |
| `flame.model-provider/remote-models.v1` | query | installation | Read model identities from the exact configured provider endpoint. |
| `flame.model-provider/stream.v1` | command | installation | Answer one chat request with the provider's own deltas, and bind their complete response to the final receipt. Stream chunks: schema.json#/$defs/StreamV1Chunk; final result: schema.json#/$defs/StreamV1Output. |
| `flame.model-provider/verify.v1` | query | installation | Prove the exact configured connection authenticates with its provider. |
