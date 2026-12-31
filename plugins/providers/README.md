# Installed Scope model adapters

This backend supplies `flame.model-provider.v1` through Scope. Each provider
profile owns its endpoints, catalog and implementation of chat, token counting
and embeddings. Runtime owns selection, trust, request admission, accounting,
telemetry and execution recovery.

The Runtime requests the selected provider IDs through
`flame.model-provider/profiles.v1`. Each adapter returns each requested
profile it hosts once. A profile describes the adapter's published policy,
model limits and prices for a plugin release. A restart of the same release
must publish the same facts. Runtime checks these declarations on demand and
discards them when the backend exits. Endpoint model discovery and saved
connections remain live.

## Configure a connection

1. Select the contribution for `flame.model-provider.v1/<provider-id>` in
   plugin management. For the CLI, inspect `flame plugins roles` and send
   `role`, `version` and the chosen candidate as `selected` to
   `flame plugins choose --request '<JSON>'`. Fresh stores
   grant the shipped adapter its [published IDs](package/io.github.tangerg.flame/model-providers.generated.json).
   [Managed credentials](../../runtime/README.md#managed-credentials) are
   resolved against the exact admitted provider release and endpoint for
   chat, embeddings, discovery and probes. Unlinking removes the reference
   without deleting the operator’s key.
2. Enable [Model settings](../model-settings/README.md) and open its
   `model-providers` entry to connect a provider and choose
   the utility and embedding models. A saved connection takes the place of the
   one in the launch configuration, which applies again once it is removed. See
   [Runtime configuration](../../runtime/config/config.example.yaml).
3. Use the base URL policy shown for the selected profile. Keep the gateway
   mount path. Anthropic and Google append their API version. OpenAI-compatible
   gateways take a versioned API base. Azure uses the resource's `/openai/v1`
   base and a deployment name.

Search for **Embedding model** to see providers that offer embeddings.
Select a default or use **Custom…** to enter a model ID. For Azure OpenAI,
enter the deployment name. Saving the selection records the name without
checking whether the deployment exists.

**Test connection** reports the status of the version it tested. If the
configuration changes before a reply arrives, the row still lets you check
the original command. Run a new test for the current configuration.

For Azure, set the optional `azure-deployments` installation input to a map
such as `{"https://resource.openai.azure.com/openai/v1":["team-chat"]}`.
Discovery matches the normalized origin and escaped path. Declare a resource
once. Verification reads its `/openai/v1/models` endpoint.

Saving a connection tests it. **Test connection** repeats the test of what is
saved. It uses model discovery when supported. A successful empty
catalog confirms reachability. Profiles without discovery, such as DeepSeek,
perform a model exchange using the default model.
Removing a saved connection clears its endpoint and API key in one command.

## Request options

Both Anthropic Messages profiles send the configured API key as a bearer
credential. The compatible profile uses revision `2023-06-01` and scopes
signed thinking to that provider. Native Anthropic enables ephemeral prompt
caching. Explicit `anthropic/request` options replace that namespace.
Gateways accept request extensions through
`anthropic-compatible/anthropic_request` and `openai-compatible/openai_request`.

## Requests and recovery

Each request brings the connection that Runtime holds at that moment, and the
backend keeps neither. A changed key or base URL applies from the next request
of every Run, including one that waited or outlived a restart. Embedding space
identity uses the exact provider, model and endpoint and excludes credential
rotation.

The transport can prove a failed dial never sent a request when it observed
one connection acquisition and obtained no connection. A response from
the provider or a lost receipt after dispatch cannot establish this.
A final client-error response such as a rejected model name records a
failed attempt. The Session can accept another request. Timeouts, redirects,
server errors and interrupted exchanges leave the outcome unconfirmed.
Runtime sends an exchange once and the backend refuses redirects on POST.
A stream ends with the final response digest and any observed failure. Runtime
verifies the digest before delivering the ending delta.

A Run holds no release of this plugin while it waits. If the provider is turned
off, has no key or is served by no plugin when the Run needs it, the Run ends
there with `model_unavailable`. After a restart without such a plugin, a waiting
Run refuses answers and keeps waiting until one serves its provider.

Run `go generate ./plugins/providers/backend` from the repository root after
changing the registry. Rebuild and select the new package digest.
