import { type ModelInfo, type Provider, type RoleModel } from "@flame/runtime-client/wire";
import { VISUAL_PRIMARY_MODEL_CONTEXT_WINDOW } from "./agentFixtureFacts";
const catalogEntry = {
  default: false,
  deprecated: false,
  enabled: true,
  pricing: [],
  options: { type: "object", additionalProperties: false },
  limits: {},
  capabilities: {
    input: [],
    output: [],
    efforts: [],
    reasoning: false,
    tools: false,
    structured: false,
  },
} satisfies Omit<ModelInfo, "provider" | "model" | "name">;
export const VISUAL_MODELS: ModelInfo[] = [
  {
    ...catalogEntry,
    model: "gpt-5.6-sol",
    provider: "openai",
    name: "GPT-5.6 Sol",
    default: true,
    capabilities: {
      input: ["text", "image", "pdf"],
      output: ["text"],
      reasoning: true,
      efforts: ["none", "low", "medium", "high", "xhigh", "max"],
      defaultEffort: "medium",
      tools: true,
      structured: true,
    },
    limits: {
      context: String(VISUAL_PRIMARY_MODEL_CONTEXT_WINDOW),
      maxInput: "922000",
      maxOutput: "128000",
    },
    knowledgeCutoff: "2026-02-16",
  },
  {
    ...catalogEntry,
    model: "qwen-mt-plus",
    provider: "alibaba",
    name: "Qwen MT Plus",
    capabilities: { ...catalogEntry.capabilities, input: ["text"], output: ["text"] },
    limits: { context: "32768" },
  },
];

const profileFacts = {
  endpoint: "configurable",
  credentialRequired: true,
  source: {
    installationId: "66666666-6666-4666-8666-666666666666",
    release: "b".repeat(64),
    contributionId: "model-provider",
    contract: "flame.model-provider.v1",
    contractDigest: "c".repeat(64),
  },
} as const;
const VISUAL_PROVIDERS: Provider[] = [
  {
    enabled: true,
    id: "openai",
    version: "openai",
    name: "OpenAI",
    baseUrl: "https://api.openai.com/v1",
    credential: { configured: true },
    credentialSource: "stored",

    configured: true,
    profile: {
      ...profileFacts,
      embeddingCapable: true,
      defaultEmbeddingModel: "text-embedding-3-large",
    },
  },
  {
    enabled: true,
    id: "anthropic",
    version: "anthropic",
    name: "Anthropic",
    credential: { configured: false },
    baseUrl: "https://api.anthropic.com",

    configured: false,
    profile: { ...profileFacts, embeddingCapable: false },
  },
];

export interface VisualModelFacts {
  providers: Provider[];
  models: ModelInfo[];
  utility: RoleModel;
  embedding: RoleModel;
}

export const VISUAL_MODEL_FACTS: VisualModelFacts = {
  providers: VISUAL_PROVIDERS,
  models: VISUAL_MODELS,
  utility: {
    role: "utility",
    version: "initial-utility",
    model: { provider: VISUAL_MODELS[0]!.provider, model: VISUAL_MODELS[0]!.model },
  },
  embedding: { role: "embedding", version: "initial-embedding", model: null },
};

export const SCROLLING_MODEL_FACTS: VisualModelFacts = {
  ...VISUAL_MODEL_FACTS,
  models: [
    ...VISUAL_MODELS,
    ...Array.from({ length: 20 }, (_, index) => ({
      ...VISUAL_MODELS[0]!,
      model: `panel-focus-${index}`,
      name: `Panel focus model ${index}`,
      default: false,
    })),
  ],
};

const LONG_MODEL_NAME = "Research model for detailed workspace analysis with extended context";
const LONG_MODEL_ID = "workspace-analysis-2026-10-extended-context";
export const LONG_MODEL_FACTS: VisualModelFacts = {
  providers: VISUAL_PROVIDERS.map((provider) => ({
    ...provider,
    configured: true,
    profile: {
      ...profileFacts,
      embeddingCapable: true,
      defaultEmbeddingModel: `${provider.id}-embedding-default`,
    },
  })),
  models: [
    { ...catalogEntry, provider: "openai", model: LONG_MODEL_ID, name: LONG_MODEL_NAME },
    { ...catalogEntry, provider: "openai", model: "research-one", name: "Research model" },
    { ...catalogEntry, provider: "anthropic", model: "research-two", name: "Research model" },
  ],
  utility: {
    role: "utility",
    version: "initial-utility",
    model: { provider: "openai", model: LONG_MODEL_ID },
  },
  embedding: {
    role: "embedding",
    version: "initial-embedding",
    model: { provider: "openai", model: "custom-embedding" },
  },
};
