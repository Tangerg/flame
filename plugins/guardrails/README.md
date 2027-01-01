# Guardrails

This backend owns an exact protected-phrase policy in private `guardrails.db`.
Its `flame.model-input.v1` decoration inspects the complete composed Scope request
before provider dispatch. A matching JSON string token returns `protected_content`.
An empty `transform.v2` result lets Runtime keep the request unchanged. The
backend has no UI, model Tools, provider client or host callbacks. It does not
retain inspected requests.
The backend activates on its first policy or model-input call.

Install and enable the built package and include `guardrails-input` in the input
contract's composition order. Inspect `flame.guardrails/get-policy.v1`, then change
the policy with `flame.guardrails/replace-policy.v1` and a command identity:

```json
{
  "expectedRevision": 1,
  "phrases": ["confidential@example.test", "internal-project-codename"]
}
```

The initial empty list allows requests. Each phrase is a case-sensitive UTF-8
substring, up to 512 bytes; at most 32 distinct, nonblank phrases are admitted.
Replacing with `[]` explicitly clears the policy. Inspection returns only revision
and phrase count. Refusals contain a stable category and no matching value. The
phrases stand only in this backend's private policy. The records of the commands
that set them keep a digest.

JSON string decoding covers message/context text, Tool definitions and schemas,
request options and metadata, including escaped strings and object member names.
The matcher does not classify arbitrary PII, decode binary media, normalize case,
or interpret application-encoded strings or numeric values as text. Its guarantee
is exact protected phrases in the decoded Scope JSON strings. Rejection preserves
the captured model, Tool contracts, output envelope and authored conversation.

Policy replacement and its receipt commit atomically at the inspected revision.
Reused identities replay the original summary; changed inputs conflict. A stored
policy that cannot be read and an unavailable contributor refuse the request
rather than silently supplying an empty policy. Each new input query uses the
current policy; prior provider exchanges and authored history retain their
existing core owners. Runtime owns ordering, final request admission,
execution failure and accounting.

Regenerate the management and input contracts with:

```sh
make generate
```

Follow [the contract publishing workflow](../README.md#publishing-plugin-contracts).
