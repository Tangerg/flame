import type {
  GetModelRoleRequest,
  ListModelsRequest,
  ListProvidersRequest,
  ModelInfo,
  ModelRole,
  Page,
  PROBLEM_CODES,
  Probe,
  Provider,
  ProviderProfile,
  RoleModel,
  TestProviderRequest,
  UpdateProviderRequest,
} from "@flame/runtime-client/wire";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

const VISUAL_PROVIDER_STATES = [
  "changed",
  "lost",
  "superseded",
  "unread",
  "none",
  "empty",
] as const;
export type VisualProviderState = (typeof VISUAL_PROVIDER_STATES)[number];

export const isVisualProviderState = (value: string | null): value is VisualProviderState =>
  VISUAL_PROVIDER_STATES.includes(value as VisualProviderState);

const GATEWAY = "https://gateway.example/model-service";
const AZURE_PATH = "/openai/v1";
const VERSIONED = { example: `${GATEWAY}/v1` };

const offered = (about: Partial<ProviderProfile> = {}): ProviderProfile => ({
  endpoint: "configurable",
  endpointPolicy: VERSIONED,
  credentialRequired: true,
  embeddingCapable: false,
  source: {
    installationId: "66666666-6666-4666-8666-666666666666",
    release: "b".repeat(64),
    contributionId: "model-provider",
    contract: "flame.model-provider.v1",
    contractDigest: "c".repeat(64),
  },
  ...about,
});

const provider = (id: string, about: Partial<Provider> = {}): Provider => ({
  id,
  name: id,
  version: `${id}@1`,
  enabled: true,
  configured: false,
  credential: { configured: false },
  profile: offered(),
  ...about,
});

const keyed = (connectionSource: Provider["connectionSource"]) => ({
  configured: true,
  credential: { configured: true },
  connectionSource,
});

const embeds = (defaultEmbeddingModel: string) =>
  offered({ embeddingCapable: true, defaultEmbeddingModel });

export const VISUAL_PROVIDERS: readonly Provider[] = [
  provider("alibaba", { profile: embeds("text-embedding-v4") }),
  provider("anthropic", {
    profile: offered({ endpointPolicy: { example: GATEWAY, appendsPath: "/v1" } }),
  }),
  provider("anthropic-compatible", {
    profile: offered({
      endpoint: "required",
      endpointPolicy: { example: GATEWAY, appendsPath: "/v1" },
    }),
  }),
  provider("azureopenai", {
    profile: offered({
      endpoint: "required",
      embeddingCapable: true,
      endpointPolicy: {
        example: `https://resource.openai.azure.com${AZURE_PATH}`,
        requiredSuffix: AZURE_PATH,
      },
    }),
  }),
  provider("deepseek", keyed("launch")),
  provider("fireworks"),
  provider("google", {
    profile: {
      ...embeds("gemini-embedding-2"),
      endpointPolicy: { example: GATEWAY, appendsPath: "/v1beta" },
    },
  }),
  provider("groq"),
  provider("huggingface"),
  provider("minimax"),
  provider("mistral", { profile: embeds("mistral-embed") }),
  provider("moonshot", keyed("managed")),
  provider("openai", { ...keyed("saved"), profile: embeds("text-embedding-3-large") }),
  provider("openai-compatible", {
    ...keyed("saved"),
    enabled: false,
    baseUrl: "http://studio.local:11434/v1",
    profile: offered({ endpoint: "required" }),
  }),
  provider("openrouter"),
  provider("perplexity"),
  provider("together"),
  provider("xai"),
  provider("xiaomi", { ...keyed("saved"), configured: false, profile: null }),
  provider("zhipu"),
];

export interface VisualModelFacts {
  providers: Provider[];
  models: ModelInfo[];
  utility: RoleModel;
  embedding: RoleModel;
}

const refuse = (code: keyof typeof PROBLEM_CODES, message: string): never => {
  throw new VisualRefusal(code, message, true);
};

const unset = (current: Provider): Provider => {
  const { baseUrl: _, connectionSource: __, ...kept } = current;
  return { ...kept, configured: false, credential: { configured: false } };
};

/** Lets a visual test say which key the provider would refuse. */
const isRejected = (key: string) => key.startsWith("bad");

export class VisualProviders {
  #providers: Provider[];
  readonly #models: readonly ModelInfo[];
  readonly #roles: Record<ModelRole, RoleModel>;
  readonly #rejecting = new Set<string>();
  readonly #isUnread: boolean;
  #state: VisualProviderState | undefined;

  constructor(
    { providers, models, utility, embedding }: VisualModelFacts,
    state: VisualProviderState | undefined,
    private readonly changed: () => void,
  ) {
    const isUnset = state === "none" || state === "empty";
    this.#state = state;
    this.#isUnread = state === "unread";
    this.#models = models;
    this.#providers =
      state === "empty"
        ? []
        : structuredClone(
            isUnset ? providers.filter(({ profile }) => profile).map(unset) : providers,
          );
    this.#roles = {
      utility: isUnset ? { ...utility, model: null } : utility,
      embedding,
    };
  }

  list({ enabled }: ListProvidersRequest = {}): Page<Provider> {
    return {
      items: structuredClone(
        this.#providers.filter((one) => enabled === undefined || one.enabled === enabled),
      ),
    };
  }

  models({ provider }: ListModelsRequest): Page<ModelInfo> {
    if (this.#rejecting.has(provider) || (this.#isUnread && provider === "deepseek")) {
      return refuse("catalog_unavailable", "The provider could not supply a model catalog.");
    }
    return { items: this.#models.filter((model) => model.provider === provider) };
  }

  role({ role }: GetModelRoleRequest): RoleModel {
    return this.#roles[role];
  }

  setRole({ role, version, model }: RoleModel): RoleModel {
    if (this.#state === "changed") {
      this.#roles[role] = { ...this.#roles[role], version: crypto.randomUUID() };
    }
    return this.#command(() => {
      if (this.#roles[role].version !== version) {
        return refuse("version_conflict", "The role changed since it was read.");
      }
      return (this.#roles[role] = { role, version: crypto.randomUUID(), model });
    });
  }

  update({ provider: id, version, enabled, credential, baseUrl }: UpdateProviderRequest): Provider {
    return this.#command(() => {
      const current = this.#exact(id, version);
      const key = credential?.op === "set" ? credential.value : undefined;
      if (key !== undefined && key.trim() !== key) {
        return refuse("secret_invalid", "The key has surrounding spaces.");
      }
      const address = baseUrl === undefined ? current.baseUrl : (baseUrl ?? undefined);
      const isMoved = address !== current.baseUrl;
      const isLaunched = current.connectionSource === "launch";
      if (isMoved && !credential && current.credential.configured && !isLaunched) {
        return refuse("secret_invalid", "A new destination needs a new credential.");
      }
      const { baseUrl: _, connectionSource: __, ...kept } = current;
      const isKeyed =
        key !== undefined || (!credential && !isMoved && current.credential.configured);
      const isChanged = isMoved || credential !== undefined;
      const source = isChanged && (isKeyed || address) ? "saved" : current.connectionSource;
      if (key) {
        if (isRejected(key)) {
          this.#rejecting.add(id);
        } else {
          this.#rejecting.delete(id);
        }
      }
      const next: Provider = {
        ...kept,
        enabled: enabled ?? current.enabled,
        version: following(current),
        credential: { configured: isKeyed },
        configured:
          isKeyed &&
          current.profile !== null &&
          (current.profile.endpoint !== "required" || address !== undefined),
        ...((isKeyed || address) && source && { connectionSource: source }),
        ...(address && { baseUrl: address }),
      };
      this.#providers = this.#providers.map((other) => (other === current ? next : other));
      return next;
    });
  }

  async test({ provider: id, version }: TestProviderRequest): Promise<Probe> {
    await new Promise((resolve) => setTimeout(resolve, 900));
    return this.#command<Probe>(() => {
      const { baseUrl, configured, enabled } = this.#exact(id, version);
      const isReached = !baseUrl || !new URL(baseUrl).hostname.endsWith(".invalid");
      return {
        state:
          !configured || !enabled
            ? "notConfigured"
            : this.#rejecting.has(id)
              ? "invalidCredentials"
              : isReached
                ? "reachable"
                : "failed",
      };
    });
  }

  #command<T>(run: () => T): T {
    const mishap = this.#state;
    this.#state = undefined;
    if (mishap === "changed") this.#advance();
    try {
      const value = run();
      if (mishap === "superseded") this.#advance();
      if (mishap === "lost" || mishap === "superseded") throw new VisualLostReply(value);
      return value;
    } finally {
      this.changed();
    }
  }

  #advance() {
    this.#providers = this.#providers.map((other) => ({ ...other, version: following(other) }));
  }

  #exact(id: string, version: string): Provider {
    const found =
      this.#providers.find((other) => other.id === id) ??
      refuse("invalid_params", "The provider is not supported.");
    if (found.version !== version) {
      refuse("source_changed", "The provider changed since it was read.");
    }
    return found;
  }
}

function following({ id, version }: Provider): string {
  return `${id}@${Number(version.split("@")[1]) + 1}`;
}
