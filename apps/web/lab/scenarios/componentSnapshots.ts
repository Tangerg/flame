import {
  type UsageReport,
  type UsageBucket,
  type PluginInstallation,
  type Role,
  type Source,
  type Release,
} from "@flame/runtime-client/wire";
import { CAPABILITY as NATIVE_SESSIONS_CAPABILITY } from "../../../../plugins/acp/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as FILE_WATCH_CAPABILITY } from "../../../../plugins/filewatch/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as PULL_REQUESTS_CAPABILITY } from "../../../../plugins/github/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as RESEARCH_CAPABILITY } from "../../../../plugins/knowledgebase/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as MEMORY_CAPABILITY } from "../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as SCHEDULES_CAPABILITY } from "../../../../plugins/schedules/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as USAGE_REPORTS_CAPABILITY } from "../../../../plugins/usagereports/component/methods.generated";
import { VISUAL_PLUGIN_DIGEST, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { type MethodOutputs as UsageReportOutputs } from "../../../../plugins/usagereports/component/methods.generated";
import { VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { METHODS as USAGE_REPORT_METHODS } from "../../../../plugins/usagereports/contracts/methods";
export const VISUAL_MEMORY_BINDING: Source = {
  installationId: "11111111-1111-4111-8111-111111111111",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "memory-provider",
  contract: MEMORY_CAPABILITY.reference,
  contractDigest: MEMORY_CAPABILITY.contract,
};

export const VISUAL_SCHEDULES_BINDING: Source = {
  installationId: "22222222-2222-4222-8222-222222222222",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "schedules-provider",
  contract: SCHEDULES_CAPABILITY.reference,
  contractDigest: SCHEDULES_CAPABILITY.contract,
};

export const VISUAL_FILE_WATCH_BINDING: Source = {
  installationId: "55555555-5555-4555-8555-555555555555",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "filewatch-operations",
  contract: FILE_WATCH_CAPABILITY.reference,
  contractDigest: FILE_WATCH_CAPABILITY.contract,
};

export const VISUAL_PULL_REQUESTS_BINDING: Source = {
  installationId: "66666666-6666-4666-8666-666666666666",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "github-operations",
  contract: PULL_REQUESTS_CAPABILITY.reference,
  contractDigest: PULL_REQUESTS_CAPABILITY.contract,
};

export const VISUAL_NATIVE_SESSIONS_BINDING: Source = {
  installationId: "77777777-7777-4777-8777-777777777777",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "native-sessions",
  contract: NATIVE_SESSIONS_CAPABILITY.reference,
  contractDigest: NATIVE_SESSIONS_CAPABILITY.contract,
};

export const VISUAL_RESEARCH_BINDING: Source = {
  installationId: "88888888-8888-4888-8888-888888888888",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "knowledgebase-operations",
  contract: RESEARCH_CAPABILITY.reference,
  contractDigest: RESEARCH_CAPABILITY.contract,
};

export const VISUAL_USAGE_REPORTS_BINDING: Source = {
  installationId: "44444444-4444-4444-8444-444444444444",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "usage-reports",
  contract: USAGE_REPORTS_CAPABILITY.reference,
  contractDigest: USAGE_REPORTS_CAPABILITY.contract,
};

function usageBucket(
  calls: number,
  input: string | undefined,
  output: string | undefined,
  price: string | undefined,
  missing = 0,
  unpriced = 0,
): UsageBucket {
  return {
    callCount: calls,
    tokens: {
      ...(input !== undefined ? { input } : {}),
      ...(output !== undefined ? { output } : {}),
      completeness: missing === calls ? "unknown" : missing > 0 ? "partial" : "complete",
    },
    estimated: price === undefined ? [] : [{ currency: "USD", amount: price }],
    cost: [],
    coverage: {
      possible: calls,
      reported: calls - missing,
      missing,
      estimated: calls - unpriced,
      unpriced,
      priced: 0,
      settled: calls - missing,
      failed: 0,
      unknown: missing,
    },
  };
}
export const VISUAL_USAGE: UsageReport = {
  observedAt: "2026-10-20T00:00:00Z",
  until: "2026-10-20T00:00:00Z",
  zone: "UTC",
  sessions: 7,
  runs: 24,
  totals: usageBucket(24, "128400", "41900", "4.12"),
  items: [
    {
      provider: "openai",
      model: "gpt-5.6-sol",
      day: "2026-10-18",
      origin: "human",
      ...usageBucket(18, "96300", "31200", "3.04"),
    },
    {
      provider: "anthropic",
      model: "claude-opus-5",
      day: "2026-10-19",
      origin: "automatic",
      ...usageBucket(6, "32100", "10700", "1.08"),
    },
  ],
};
function savedUsage(id: string, since: string, observedAt: string, totals: UsageBucket) {
  return {
    id: id.repeat(64),
    period: "daily" as const,
    observedAt,
    since,
    summary: {
      observedAt,
      until: observedAt,
      from: since,
      zone: "UTC",
      totals,
      items: [{ day: since.slice(0, 10), ...totals }],
      sessions: 1,
      runs: totals.callCount,
    },
  };
}
export const VISUAL_USAGE_REPORTS: readonly UsageReportOutputs[typeof USAGE_REPORT_METHODS.get][] =
  [
    {
      id: "b".repeat(64),
      period: "weekly",
      observedAt: VISUAL_USAGE.observedAt,
      since: "2026-10-13T00:00:00Z",
      summary: { ...VISUAL_USAGE, from: "2026-10-13T00:00:00Z" },
    },
    savedUsage(
      "a",
      "2026-10-19T08:00:00Z",
      "2026-10-20T08:00:00Z",
      usageBucket(6, "9007199254740993", "0", "0", 0, 1),
    ),
    savedUsage(
      "c",
      "2026-10-18T08:00:00Z",
      "2026-10-19T08:00:00Z",
      usageBucket(3, "420", "18", "0.025", 1, 2),
    ),
    savedUsage(
      "d",
      "2026-10-17T08:00:00Z",
      "2026-10-18T08:00:00Z",
      usageBucket(1, undefined, undefined, undefined, 1, 1),
    ),
  ];

export function visualPackage(
  id: string,
  name: string,
  digest: string,
  declarations: Partial<Pick<Release, "servers" | "contributions" | "components" | "points">>,
) {
  const selected = {
    digest,
    name,
    title: name,
    description: "",
    localizedTitles: {},
    localizedDescriptions: {},
    packageVersion: "2.0.0",
    isolated: false,
  };
  const installation: PluginInstallation = {
    management: "manual",
    id,
    source: { kind: "catalog", catalogId: "visual", entryId: name, sha256: digest },
    enabled: true,
    inputs: {},
    disabledServers: [],
    disabledSkills: [],
    realization: "available",
    presentation: "admitted",
    unavailableBackends: [],
    version: "1",
    selected,
  };
  const release: Release = {
    installationId: id,
    release: digest,
    summary: selected,
    contributions: [],
    values: [],
    points: [],
    terminalViews: [],
    components: [],
    servers: [],
    inputs: [],
    skills: [],
    locales: [],
    themes: [],
    diagnostics: [],
    assets: [],
    ...declarations,
  };
  return { installation, release };
}

const sources = [
  [VISUAL_MEMORY_BINDING, "memory", MEMORY_CAPABILITY],
  [VISUAL_SCHEDULES_BINDING, "schedules", SCHEDULES_CAPABILITY],
  [VISUAL_USAGE_REPORTS_BINDING, "usagereports", USAGE_REPORTS_CAPABILITY],
  [VISUAL_FILE_WATCH_BINDING, "filewatch", FILE_WATCH_CAPABILITY],
  [VISUAL_PULL_REQUESTS_BINDING, "github", PULL_REQUESTS_CAPABILITY],
  [VISUAL_NATIVE_SESSIONS_BINDING, "acp", NATIVE_SESSIONS_CAPABILITY],
  [VISUAL_RESEARCH_BINDING, "knowledgebase", RESEARCH_CAPABILITY],
] as const;

export const VISUAL_PACKAGES = sources.map(([source, server, contract]) =>
  visualPackage(source.installationId, `flame.${server}`, source.release, {
    contributions: [
      {
        id: source.contributionId,
        source,
        serverId: server,
        operations: [],
        composition: contract.composition,
        scope: contract.scope,
        roles: contract.composition === "selection" ? [contract.reference] : [],
        requirements: [],
        afterRun: false,
        background: false,
      },
    ],
    servers: [
      {
        id: server,
        args: [],
        onDemand: false,
        ...(server === "usagereports"
          ? { runtime: "node", entry: "backend/start.mjs" }
          : { runtime: "native", entry: `bin/${server}` }),
      },
    ],
  }),
);

export const VISUAL_PLUGIN_PROVIDERS: Role[] = VISUAL_PACKAGES.flatMap(({ release }) =>
  release.contributions.flatMap(({ source, roles }) =>
    roles.map((role) => ({
      role,
      version: "1",
      availability: "available",
      choice: {
        installationId: source.installationId,
        contributionId: source.contributionId,
        contractDigest: source.contractDigest,
      },
      resolved: source,
      candidates: [source],
    })),
  ),
);
