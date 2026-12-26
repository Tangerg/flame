import {
  type UsageReport,
  type TokenUsage,
  type UsageSummary,
  type PluginInstallation,
  type PluginLabel,
  type Role,
  type Source,
  type Release,
} from "@flame/runtime-client/wire";
import { CAPABILITY as NATIVE_SESSIONS_CAPABILITY } from "../../../../plugins/acp/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as FILE_WATCH_CAPABILITY } from "../../../../plugins/filewatch/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as PULL_REQUESTS_CAPABILITY } from "../../../../plugins/github/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as CONSOLE_CAPABILITY } from "../../../../plugins/workspace-console/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as DOCUMENTS_CAPABILITY } from "../../../../plugins/deliverables/component/methods.generated";
import { CAPABILITY as RESEARCH_CAPABILITY } from "../../../../plugins/knowledgebase/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as MEMORY_CAPABILITY } from "../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as SCHEDULES_CAPABILITY } from "../../../../plugins/schedules/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as USAGE_REPORTS_CAPABILITY } from "../../../../plugins/usagereports/component/methods.generated";
import {
  VISUAL_MEMORY_INSTALLATION,
  VISUAL_PLUGIN_DIGEST,
  VISUAL_WORKSPACE_PATH,
} from "./agentFixtureFacts";
import { type MethodOutputs as UsageReportOutputs } from "../../../../plugins/usagereports/component/methods.generated";
import { VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { METHODS as USAGE_REPORT_METHODS } from "../../../../plugins/usagereports/contracts/methods";
export const VISUAL_MEMORY_BINDING: Source = {
  installationId: VISUAL_MEMORY_INSTALLATION,
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "memory-operations",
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

export const VISUAL_CONSOLE_BINDING: Source = {
  installationId: "ac073fae-21fe-405e-81ca-1f9b45b15170",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "console",
  contract: CONSOLE_CAPABILITY.reference,
  contractDigest: CONSOLE_CAPABILITY.contract,
};

export const VISUAL_DOCUMENTS_BINDING: Source = {
  installationId: "99999999-9999-4999-8999-999999999999",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "deliverables",
  contract: DOCUMENTS_CAPABILITY.reference,
  contractDigest: DOCUMENTS_CAPABILITY.contract,
};

export const VISUAL_ARTIFACT_BINDING: Source = {
  installationId: VISUAL_DOCUMENTS_BINDING.installationId,
  release: VISUAL_DOCUMENTS_BINDING.release,
  contributionId: "research-artifact",
  contract: "flame.research-artifact.v1",
  contractDigest: VISUAL_PLUGIN_DIGEST,
};
export const VISUAL_ARTIFACT_REQUIREMENT = {
  id: "research-artifacts",
  contract: VISUAL_ARTIFACT_BINDING.contract,
  optional: true,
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

function usage(
  calls: number,
  tokens: Pick<TokenUsage, "input" | "output"> | undefined,
  price: string | undefined,
  missing = 0,
  unpriced = 0,
): UsageSummary {
  const reported = calls - missing;
  return {
    calls,
    completed: reported,
    failed: 0,
    unknown: missing,
    reported,
    priced: calls - unpriced,
    tokens,
    cost: price === undefined ? undefined : { currency: "USD", amount: price },
  };
}
export const VISUAL_USAGE: UsageReport = {
  observedAt: "2026-10-20T00:00:00Z",
  until: "2026-10-20T00:00:00Z",
  zone: "UTC",
  sessions: 7,
  runs: 24,
  totals: usage(24, { input: "128400", output: "41900" }, "4.12"),
  items: [
    {
      provider: "openai",
      model: "gpt-5.6-sol",
      day: "2026-10-18",
      use: "interaction",
      ...usage(18, { input: "96300", output: "31200" }, "3.04"),
    },
    {
      provider: "anthropic",
      model: "claude-opus-5",
      day: "2026-10-19",
      use: "utility",
      ...usage(6, { input: "32100", output: "10700" }, "1.08"),
    },
  ],
};
function savedUsage(id: string, since: string, observedAt: string, totals: UsageSummary) {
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
      runs: totals.calls,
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
      usage(6, { input: "9007199254740993", output: "0" }, "0", 0, 1),
    ),
    savedUsage(
      "c",
      "2026-10-18T08:00:00Z",
      "2026-10-19T08:00:00Z",
      usage(3, { input: "420", output: "18" }, "0.025", 1, 2),
    ),
    savedUsage(
      "d",
      "2026-10-17T08:00:00Z",
      "2026-10-18T08:00:00Z",
      usage(1, undefined, undefined, 1, 1),
    ),
  ];

export function visualPackage(
  id: string,
  name: string,
  digest: string,
  declarations: Partial<Pick<Release, "backend" | "contributions" | "components" | "points">>,
  { title = name, localizedTitles = {} }: Partial<PluginLabel> = {},
) {
  const selected = {
    digest,
    name,
    title,
    description: "",
    localizedTitles,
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
    disabledSkills: [],
    realization: "available",
    presentation: "admitted",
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
    inputs: [],
    skills: [],
    locales: [],
    themes: [],
    omissions: { fields: [], skills: [] },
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
  [VISUAL_CONSOLE_BINDING, "workspace-console", CONSOLE_CAPABILITY],
  [VISUAL_DOCUMENTS_BINDING, "deliverables", DOCUMENTS_CAPABILITY],
  [VISUAL_RESEARCH_BINDING, "knowledgebase", RESEARCH_CAPABILITY],
] as const;

const labels = import.meta.glob<PluginLabel>(
  "../../../../plugins/*/package/io.github.tangerg.flame/declaration.json",
  { import: "default", eager: true },
);

export const VISUAL_PACKAGES = sources.map(([source, name, contract]) =>
  visualPackage(
    source.installationId,
    `flame.${name}`,
    source.release,
    {
      contributions: [
        {
          id: source.contributionId,
          source,
          operations: [],
          composition: contract.composition,
          scope: contract.scope,
          roles: contract.composition === "selection" ? [contract.reference] : [],
          requirements: name === "knowledgebase" ? [VISUAL_ARTIFACT_REQUIREMENT] : [],
          background: false,
        },
        ...(name === "deliverables"
          ? [
              {
                id: VISUAL_ARTIFACT_BINDING.contributionId,
                source: VISUAL_ARTIFACT_BINDING,
                operations: [],
                composition: "collection" as const,
                scope: "installation" as const,
                roles: [],
                requirements: [],
                background: false,
              },
            ]
          : []),
      ],
      backend: {
        args: [],
        onDemand: false,
        ...(name === "usagereports" || name === "deliverables"
          ? { runtime: "node", entry: "backend/start.mjs" }
          : { runtime: "native", entry: `bin/${name}` }),
      },
    },
    labels[`../../../../plugins/${name}/package/io.github.tangerg.flame/declaration.json`],
  ),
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
