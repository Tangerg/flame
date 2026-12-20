import { RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { GOAL_RUNTIME_FEATURE } from "@/features/goal/application/goalCommands";
import { type ServerCapabilities } from "@flame/runtime-client/wire";
export const VISUAL_PRIMARY_MODEL_CONTEXT_WINDOW = 1_050_000;

export const VISUAL_COMPONENT_INSTALLATION = "33333333-3333-4333-8333-333333333333";

export const VISUAL_CONTEXT_TOKENS = 96_000;

export const VISUAL_WORKSPACE_PATH = "/Users/visual/scope";

export const VISUAL_FILE_MENTION_DRAFT = "@store";
export type VisualFileListState = "error" | "loading";

export const VISUAL_NOW = Date.parse("2026-07-31T14:30:00Z");

const VISUAL_RUNTIME_FEATURES = [
  "git",
  "mcp",
  "fileWatch",
  "plan",
  GOAL_RUNTIME_FEATURE,
  "skills",
  "plugins",
  "relocate",
  "childRuns",
  "sessionExport",
] as const;

function visualFeatureCapabilities(): Record<
  string,
  { enabled: boolean; clientOptIn: boolean; requiredByRun: boolean }
> {
  return Object.fromEntries(
    VISUAL_RUNTIME_FEATURES.map((name) => [
      name,
      { enabled: true, clientOptIn: false, requiredByRun: false },
    ]),
  );
}

export const VISUAL_CAPABILITIES: ServerCapabilities = {
  scope: "idp_11111111111111111111111111111111",
  runEvents: [],
  runtimeTopics: [
    "files.changed",
    "skills.changed",
    "plugins.changed",
    "plugins.dataChanged",
    "mcp.changed",
    "approvals.changed",
  ],
  features: visualFeatureCapabilities(),
  streamingMethods: ["runtime.watch"],
  limits: {
    runReplay: { scope: "runtimeInstanceRootSegment", maxEvents: 2_048, maxBytes: 16_777_216 },
    runtimeSubscription: {
      maxTopics: 32,
      maxWatches: 32,
      maxPaths: 256,
      maxDirectoryEntries: 10000,
      maxFileBytes: 1048576,
    },
    waitMs: 30000,
    requestBytes: 4194304,
    archiveBytes: "67108864",
    stagingMs: 3600000,
    uploadBytes: { attachment: "67108864", restore: "67108864", package: "67108864" },
    receiptMs: 86_400_000,
    mcpAuthorizationAttempts: { retentionSeconds: 600 },
  },
};

export const VISUAL_RUNTIME_ENDPOINT = "https://visual.flame.test";
export const VISUAL_RUNTIME_GENERATION = RuntimeConnectionGeneration.forProcess(
  "visual-runtime-connection",
  VISUAL_CAPABILITIES.scope,
  VISUAL_RUNTIME_ENDPOINT,
);

export const VISUAL_PLUGIN_DIGEST = "a".repeat(64);
