import { RuntimeProcess } from "@/features/connection/public/services";
import { GOAL_RUNTIME_FEATURE } from "@/features/goal/application/goalCommands";
import { type ServerCapabilities } from "@flame/runtime-client/wire";
export const VISUAL_PRIMARY_MODEL_CONTEXT_WINDOW = 1_050_000;

export const VISUAL_COMPONENT_INSTALLATION = "33333333-3333-4333-8333-333333333333";
export const VISUAL_MEMORY_INSTALLATION = "11111111-1111-4111-8111-111111111111";

export const VISUAL_CONTEXT_TOKENS = 96_000;

export const VISUAL_WORKSPACE_ID = "visual_workspace";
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

export const VISUAL_CAPABILITIES: ServerCapabilities = {
  scope: "idp_11111111111111111111111111111111",
  features: [...VISUAL_RUNTIME_FEATURES],
  store: { id: "visual-store", generation: "visual-generation" },
  methods: ["runtime.watch"],
  limits: {
    responseBytes: 134217728,
    frameBytes: 134217728,
    pageSize: 500,
    windowBytes: 1048576,
    batchSize: 64,
    maxStreams: 128,
    heartbeatMs: 15000,
    draftMs: 3600000,
    waitMs: 30000,
    requestBytes: 4194304,
    archiveBytes: "67108864",
    stagingMs: 3600000,
    uploadBytes: { attachment: "67108864", restore: "67108864", package: "67108864" },
    receiptMs: 86_400_000,
  },
};

export const VISUAL_RUNTIME_ENDPOINT = "https://visual.flame.test";
export const VISUAL_RUNTIME_PROCESS = new RuntimeProcess(
  "visual-runtime-connection",
  VISUAL_CAPABILITIES.scope,
  VISUAL_RUNTIME_ENDPOINT,
);

export const VISUAL_PLUGIN_DIGEST = "a".repeat(64);
