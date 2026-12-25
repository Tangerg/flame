# Model router

This backend owns one private routing policy in `modelrouter.db`. Its typed policy
operations and model-selection contribution share that owner. It has no UI, MCP
tools, provider clients, credentials or host callbacks.

Install and enable the built package, then explicitly select `modelrouter-selection`
for `flame.model-selection.v3`. Enabling a package alone does not choose it as the
model selector. The initial empty policy preserves each caller's exact proposal.
The backend activates on the first policy operation or selected model query.
Inspect `flame.model-router/get-policy.v2`, then replace at that revision through
`flame.model-router/replace-policy.v2` with a command identity. An example input is:

```json
{
  "expectedRevision": 1,
  "rules": [
    {
      "use": "utility",
      "selection": {
        "provider": "openai",
        "model": "gpt-5-mini",
        "reasoningEffort": ""
      },
      "ceiling": {
        "maxRequestBytes": 16384,
        "maxOutputTokens": 1024
      }
    }
  ]
}
```

Each use has at most one rule. A matching rule returns the complete provider/model/
reasoning identity. With a ceiling, a request also has to fit it: its encoded size
and its output limit; otherwise the original proposal is preserved. An omitted
ceiling matches that use unconditionally. Rules do not rank competing routes, guess
task difficulty from conversation content, discover models, or retry failed
selections.

The host names three actual uses. `interaction` is the conversation, `utility` is
background work on the model the user chose for it, and `independent` is a plugin's
own work on a model it names. A conversation outgrows its first request, so
`interaction` accepts only an unconditional rule. A bounded utility rule provides an
explicit way to send small background tasks to a cheaper configured model without
pretending to estimate monetary cost.

Policy replacement, its revision and its original-input command receipt commit in
one private transaction. Repeated command identities return the original result;
changed inputs conflict. Stale revisions refuse replacement, including across
backend restart. Missing or corrupt stored policy refuses startup rather than
recreating a default policy. Generated management contracts live beside the
generated selection contract; regenerate with:

```sh
make generate
```

Runtime admits the selected identity against its provider configuration and actual
catalog capacity, constructs the model and prices the actual endpoint. An unavailable selected model fails the use case.
Accepted Runs freeze their selection; retries do not reroute. Session preferences,
waiting executions, compaction and accounting remain core facts. Policy changes
affect only future selection queries.

Follow [the contract publishing workflow](../README.md#publishing-plugin-contracts).
