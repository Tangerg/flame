# Installed Scope model adapters

This optional backend implements `flame.model-provider.v1` with released Scope
SDKs. Its provider profiles own vendor endpoints, catalog facts and exact
construction of chat, native streaming, complete-request counting and embeddings.
No provider is inferred from a model name.

The installed settings component manages credentials, connection probes and the
utility and embedding roles through the same public Runtime operations used by
other consumers. It declares the `model-providers` settings intent so setup and
Composer navigation find its actual installation entry. The graphical client
retains only its ordinary model and provider catalogs for basic composition.
Provider setup starts with the catalog. Once a provider is configured, its
group and model roles appear first. Credential sections open on demand and
show the status of their effective key. Search matches display names and
Runtime provider identifiers in both groups and retains opened sections and
their drafts. An editor stays open when its provider changes groups.
Removing a saved connection commits the endpoint and API key clears in one
command. Connection setup and admission use the selected provider's endpoint
requirements.

One explicitly constructed component source owns unsubmitted credential drafts,
read projections and original command observations across view closes. Source or
Runtime retirement clears that state and fences stale submissions. A command
receipt settles the submitted draft and requests a fresh read. Catalog values and
role selections advance through Runtime queries. An unconfirmed command blocks
another write to the same resource and retains its original promise for reconciliation.
Later edits survive settlement, including an address changed back to the value
shown when a save began. Probe feedback belongs to the draft revision that was tested.
No plugin-owned credential registry, role state machine or module-global presenter
is introduced. Role controls fill their grid track, so they share the description's
reading axis when the row stacks.

Utility and embedding choices retain their trigger focus while the original
command is pending or unconfirmed, using the shared Select's focusable-disabled
contract. The accepted role stays visible until a known response changes it.
Role pickers lead with the catalog model name and qualify matching names
with their provider or model ID. A saved role missing from a successful
catalog read keeps its exact ID as a disabled choice with an explanation.
A role with only its current value cannot open the picker.
Disabled interaction cannot open another choice or submit another command, and
settlement leaves later credential editing and focus with that field.

A Save with an accepted or unknown outcome keeps the same unavailable action
focusable through the shared Button contract. Completion retains its current
focus without moving focus from a later field. An unconfigured provider shows
Test and Save only once it has a draft, a command or feedback, so the actions
never unmount under a Save that settled. Invalid drafts keep native disabled
behavior; editing retires the saved feedback through the existing draft owner
and enables the next valid Save. Repeated activation cannot submit the completed
or unconfirmed draft again.

A focused original-command recovery stays mounted through its pending and known
outcome until focus leaves. The confirmed label means the original outcome is
known, including a refusal shown beside it; another unknown result keeps recovery
available. This local DOM-focus projection changes neither command ownership nor
the original retry identity and never reclaims later focus or submits later edits.
Shared `RecordBody` retains raw line breaks and indentation in known refusals;
typed probe outcomes keep their current translated labels and status semantics.

Runtime supplies an immutable credential snapshot when opening a model. One
private handle retains the actual client and its supported capabilities. A
restart reconstructs that same snapshot; changing current credentials cannot
change an existing handle. Only the process handle may change on reopen.
Both the store and Runtime use `modelprovider.Chat.ValidateReopen` to verify
the complete construction, including optional metadata and capabilities.

Embedding space identity includes the exact provider,
model and configured endpoint, with credential rotation excluded.

Connection probes use the capabilities declared by the released Scope binding.
A binding with model discovery verifies credentials through that read. A
successful empty catalog still confirms reachability. A stream-only binding,
including DeepSeek, verifies one ordinary exchange with its default model.
Both Anthropic Messages bindings send the configured API key as a bearer
credential. The `anthropic-compatible` binding uses the `2023-06-01` Messages
revision, accepts its sampling controls, and scopes signed thinking to that
provider. [Claude API versions](https://platform.claude.com/docs/en/api/versioning)

The native Anthropic profile opts in to automatic prompt caching through Scope's
public Messages request extension (`cache_control: {"type":"ephemeral"}`). This
is a provider default, not a cache-hit guarantee: the vendor still owns eligibility,
retention and accounting. Explicit `anthropic/request` options replace that
namespace under Scope's normal option resolution. Generic gateways read explicit
request extensions from `anthropic-compatible/anthropic_request` and
`openai-compatible/openai_request` for their respective protocols.

The backend retains original command input and results in its private database.
An interrupted exchange remains unconfirmed and cannot be sent again under the
same command identity. A redirect during a POST exchange produces a provider
refusal before a second request can be sent under that receipt. Read-only
discovery follows Scope's origin policy. Scope collects the acknowledged deltas
and preserves the provider binding's refusal when request preparation fails.
The stream receipt stores the digest of the complete Scope response and any
observed failure.
Runtime verifies the digest before delivering the ending delta. Closing a handle
fences new work and joins accepted exchanges. Private connections and receipts
contain secrets and stay in backend storage.

The durable handle snapshot alone admits client use, including cached clients.
Closing takes exclusive use of the handle and joins its accepted exchanges
before erasing the snapshot and committing the original receipt in the same
transaction. Retiring the backend fences all handle acquisition before joining
its accepted work, including handles never loaded into the cache. Client
construction prepares and encodes its original reply before its snapshot and
receipt enter the same write transaction.

Runtime owns model selection, trust, request admission, endpoint evidence,
accounting and execution recovery. Installing this backend grants none of those
authorities to the provider. A missing or disabled selected adapter is a visible
failure; it cannot select a replacement model.

Fresh Runtime databases grant the shipped adapter the individual provider IDs in
its published scope resource. The backend registry generates that resource with
`go generate ./plugins/providers/backend`. Production and third-party installations
can coexist: select a contribution separately for each `flame.model-provider.v1/<provider-id>`
role in plugin management or with `flame plugins select-provider`. Credentials
travel only to the selected contribution for that exact provider. Disabling one
adapter leaves other providers available. A waiting Run retains its
exact release and original construction receipt. Finish waiting work with its
matching Runtime build before upgrading; no compatibility checkpoint reader is
provided.

Runtime process configuration uses `FLAME_APIKEY` for the launch provider. When
`FLAME_BASEURL` is set, that endpoint also scopes the process key. Set stored
credentials with `providers.update`. A stored credential takes precedence over
the process value. See the [Runtime configuration](../../runtime/config/config.example.yaml).

The configuration screens render the base URL example and path policy published by the installed provider profile. Preserve the gateway mount path. Anthropic and Google append their API version to that mount. OpenAI-compatible gateways take a versioned API base, and Azure uses the resource-specific `/openai/v1` base with a deployment name.

For Azure, set the optional installation input `azure-deployments` to an object
such as `{"https://resource.openai.azure.com/openai/v1":["team-chat"]}`.
Discovery matches the normalized HTTP origin and escaped mount path. Hostname
case, the default port and trailing slashes denote the same resource, which can
be declared once. Credential verification reads the resource's
`/openai/v1/models` endpoint. [Azure OpenAI REST reference](https://learn.microsoft.com/en-us/rest/api/aifoundry/azureopenai/models)
