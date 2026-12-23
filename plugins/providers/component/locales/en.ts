export const en: Record<string, string> = {
  "providers.unavailable": "Provider unavailable",
  "providers.connection.remove": "Remove saved connection",
  "providers.connection.remove.title": "Remove the saved connection?",
  "providers.connection.remove.body":
    "Flame will remove the saved base URL and API key for {{provider}}.",
  "providers.connection.removed": "Saved connection removed.",
  "providers.apiKey.replace": "Replace API key…",
  "providers.apiKey.clear": "Remove stored key",
  "providers.apiKey.clear.title": "Remove the stored key?",
  "providers.apiKey.clear.body":
    "{{provider}} loses its saved API key. You’ll need to paste it again to reconnect.",
  "providers.apiKey.aria": "{{provider}} API key",
  "providers.baseUrl.mount":
    "Enter the gateway mount. The SDK appends {{suffix}}.",
  "providers.baseUrl.apiBase":
    "Use the complete API base, including the gateway’s version path.",
  "providers.baseUrl.appends":
    "The SDK appends {{suffix}}. The resulting API path is {{path}}.",
  "providers.baseUrl.suffix": "The endpoint path must end with {{suffix}}.",
  "providers.baseUrl.invalid":
    "Enter an HTTP(S) URL without credentials, query, or fragment.",
  "providers.baseUrl.aria": "{{provider}} base URL",
  "providers.key": "API key configured",
  "providers.testOutcome.unknown": "The connection test outcome is unknown.",
  "providers.managed": "Managed",
  "providers.unlink": "Unlink managed key",
  "providers.unlink.title": "Unlink the managed key?",
  "providers.unlink.body":
    "This removes the reference for {{provider}}. The operator’s key is unchanged.",
  "providers.fromEnv": "From environment",
  "providers.save": "Save",
  "providers.saving": "Saving…",
  "providers.test": "Test",
  "providers.testing": "Testing…",
  "providers.connectionOk": "Connection OK",
  "providers.models.error": "Couldn’t load models.",
  "providers.filter": "Find providers…",
  "providers.filter.clear": "Clear provider search",
  "providers.filter.empty": "No providers match “{{query}}”.",
  "providers.configured": "Configured providers",
  "providers.available": "Providers you can add",
  "providers.empty": "No providers",
  "providers.empty.sub": "The Runtime reports no supported LLM providers.",
  "providers.utility.title": "Utility model",
  "providers.utility.desc": "Model for summaries, titles, and fact extraction.",
  "providers.utility.main": "Use Runtime default",
  "providers.embedding.title": "Embedding model",
  "providers.embedding.desc": "Improves Agent memory ranking.",
  "providers.embedding.off": "Off",
  "providers.embedding.none":
    "Add a provider that supports embeddings, such as OpenAI.",
  "providers.testOutcome.notConfigured":
    "Finish configuring the provider first.",
  "providers.testOutcome.failed":
    "The provider couldn’t be reached, or it rejected the test request.",
  "providers.apiKey.label": "API key",
  "providers.baseUrl.label": "Base URL",
  "providers.baseUrl.labelRequired": "Base URL · required",
  "providers.baseUrl.required":
    "This provider needs a base URL before it can be saved.",
  "providers.saveAndTest": "Save & test",
  "providers.saved": "Saved",
  "providers.role.loadError":
    "Couldn’t load this setting, so its current value is unknown.",
  "providers.role.stale":
    "Showing the last known value — refreshing it failed.",
  "providers.notConfigured": "Not configured",
  "providers.role.unlisted": "The current model isn’t listed in the catalog.",
  "providers.setup.done":
    "A provider is ready. Close Settings to return — your draft is still there.",
  "providers.roles.heading": "Model roles",
  "rpcError.invalid_credentials":
    "The provider rejected the API key — check it in provider settings.",
  "rpcError.timeout":
    "The request to the model provider timed out — check your connection and retry.",
  title: "Model providers",
  cancel: "Cancel",
  reading: "Loading…",
  refresh: "Refresh",
  retry: "Retry",
  "command.uncertain":
    "The original command outcome isn’t confirmed. Reconcile it before issuing another command or changing catalogs.",
  "command.reconcile": "Reconcile original command",
  "command.confirmed": "Original outcome confirmed",
  "read.retained": "The last accepted read is retained.",
  close: "Close",
  "providers.embedding.noPreset":
    "No preset embedding model is available for the configured providers.",
};
