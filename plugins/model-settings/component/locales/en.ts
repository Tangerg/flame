export const en: Record<string, string> = {
  title: "Model providers",
  "providers.search": "Search providers or model roles",
  "providers.search.none": "No matching providers or roles",
  "providers.none": "No enabled plugin offers model providers",
  "providers.unread": "Couldn’t load providers",
  "providers.ready":
    "A provider is ready. Close Settings to return — your draft is still there.",
  "providers.said.saved": "Saved.",
  "providers.said.disconnected": "Connection removed.",
  "providers.refused.changed":
    "This changed in the meantime. Check the latest version and try again.",
  "providers.group.configured": "Configured",
  "providers.group.available": "Available",
  "providers.group.plan": "Subscription plans",
  "providers.group.unavailable": "Unavailable",
  "providers.group.unavailable.note": "No enabled plugin offers them anymore.",
  "providers.incomplete": "Setup incomplete",
  "providers.connection.launch": "From Flame’s configuration",
  "providers.connection.managed": "Managed key",
  "providers.enable.named": "Use {{provider}}",
  "providers.actions": "More actions for {{provider}}",
  "providers.connect": "Connect",
  "providers.connect.named": "Connect {{provider}}",
  "providers.signIn": "Sign in",
  "providers.signIn.named": "Sign in to {{provider}}",
  "providers.account": "Manage account",
  "providers.edit.title": "Edit the {{provider}} connection",
  "providers.disconnect": "Remove connection",
  "providers.disconnect.named": "Remove the {{provider}} connection",
  "providers.disconnect.title": "Remove the {{provider}} connection?",
  "providers.disconnect.saved":
    "Everything saved for it is deleted, including the API key. You’ll need the key again to reconnect.",
  "providers.disconnect.managed":
    "Flame stops using the managed key here. The key itself is kept.",
  "providers.disconnect.address": "The saved base URL is deleted.",
  "providers.group.plan.note":
    "For conversations you take part in, not for schedules, goals that run on their own or the utility model.",
  "providers.plan": "Only for conversations you take part in.",
  "providers.test.unsupported":
    "No read-only connection test is available. No request was sent.",
  "providers.test.notEntitled":
    "There is no subscription access here. Check the plan and the workspace.",
  "providers.test.quotaExhausted":
    "A subscription limit has been reached. Check the reset time and overage settings.",
  "providers.goBalance":
    "To avoid extra charges after you reach a limit, turn off Use balance in the OpenCode Console. Go Teams enables it by default.",
  "providers.minimaxCredits":
    "Use an M Plan subscription key (sk-cp-). MiniMax may deduct purchased Credits once your quota runs out.",
  "providers.mimoKeys":
    "Choose the cluster shown in the MiMo console. Test works only with personal keys (tp-). You can save and use team keys (ttp-) without testing.",
  "providers.nano":
    "Use a Subscription only key. Flame blocks requests when the key allows balance spending.",
  "providers.poe":
    "Poe may use both included and purchased points. Test checks the combined balance.",
  "providers.ollama":
    "Cloud usage can draw on paid credits. Check your Ollama billing settings.",
  "providers.test": "Test connection",
  "providers.test.again": "Test again",
  "providers.test.running": "Testing…",
  "providers.test.previous": "Previous connection test",
  "providers.test.reachable": "Connection OK",
  "providers.test.invalidCredentials": "The provider rejected the API key.",
  "providers.test.signedOut": "The sign-in is no longer valid.",
  "providers.test.notConfigured":
    "The provider isn’t fully set up, or it’s turned off.",
  "providers.test.timedOut": "The provider didn’t answer in time.",
  "providers.test.failed":
    "The provider couldn’t be reached, or it rejected the test request.",
  "providers.test.unknown": "The result of the test is unknown.",
  "providers.models.unread": "Couldn’t load its models",
  "providers.form.apiKey": "API key",
  "providers.form.apiKey.saved": "A key is saved. Leave this empty to keep it.",
  "providers.form.apiKey.managed":
    "A managed key is in use. Leave this empty to keep it.",
  "providers.form.apiKey.launch":
    "The key comes from Flame’s configuration. A key entered here is used instead.",
  "providers.form.apiKey.missing": "Enter an API key.",
  "providers.form.apiKey.retargeted":
    "The base URL changed. Enter the API key again.",
  "providers.form.apiKey.refused":
    "This key can’t be used here. Check the key and the base URL.",
  "providers.form.baseUrl": "Base URL",
  "providers.form.baseUrl.optional": "Only needed for a gateway or proxy.",
  "providers.form.baseUrl.version":
    "Enter the complete API address, including its version path such as /v1.",
  "providers.form.baseUrl.mount":
    "Leave out {{suffix}}. It is added to every request.",
  "providers.form.baseUrl.sends": "Requests go to {{address}}.",
  "providers.form.baseUrl.suffix": "The address must end with {{suffix}}.",
  "providers.form.baseUrl.missing": "Enter the base URL.",
  "providers.form.baseUrl.invalid":
    "Enter an address that starts with http:// or https://, without a user name, query or fragment.",
  "providers.roles": "Model roles",
  "providers.role.unread": "Couldn’t load",
  "providers.role.off":
    "This model can’t be used: its provider isn’t connected or is turned off.",
  "providers.role.unlisted": "The provider doesn’t list this model.",
  "providers.utility": "Utility model",
  "providers.utility.use": "For summaries, titles and fact extraction.",
  "providers.utility.unset": "Runtime default",
  "providers.embedding": "Embedding model",
  "providers.embedding.use":
    "Used to add and search project materials and find related memories.",
  "providers.embedding.unset": "Off",
  "providers.embedding.custom": "Custom…",
  "providers.embedding.customTitle": "Custom embedding model",
  "providers.embedding.provider": "Provider",
  "providers.embedding.choose": "Choose a provider",
  "providers.embedding.name": "Model ID or deployment name",
  "providers.embedding.invalid":
    "Enter a name of up to {{limit}} characters without spaces or hidden characters.",
  "providers.embedding.byName": "Enter a model name",
  "providers.embedding.unavailable":
    "This provider no longer offers embeddings.",
  "providers.embedding.none":
    "Connect or enable a provider that offers embeddings.",
};
