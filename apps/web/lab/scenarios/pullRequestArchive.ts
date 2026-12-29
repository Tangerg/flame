import type { CallPluginRequest } from "@flame/runtime-client/wire";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../plugins/github/package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "../../../../plugins/github/component/methods";
import { VISUAL_NOW } from "./agentFixtureFacts";
import { VISUAL_PULL_REQUESTS_BINDING } from "./componentSnapshots";
import { VISUAL_PROJECTS } from "./scheduleSnapshot";
import { VisualLostReply, visualPluginRefusal, VisualRefusal } from "./visualRefusal";

type Pull = MethodOutputs[typeof METHODS.pull];
type ChangedFile = MethodOutputs[typeof METHODS.files]["files"][number];
type Work = MethodOutputs[typeof METHODS.work];
type Version = Work["versions"][number];
type Finding = Work["findings"][number];
type Link = MethodInputs[typeof METHODS.work];
type Change = MethodInputs[typeof METHODS.update];

const VISUAL_PULL_REQUEST_STATES = [
  "empty",
  // The first recheck of the newest commits is still running.
  "rechecking",
  // GitHub refuses the token, or hides one of the pull requests.
  "unauthorized",
  "missing",
  "moved",
  // What the first command meets.
  "conflict",
  "lost",
  // GitHub gives no usable answer to what is published.
  "unconfirmed",
] as const;
export type VisualPullRequestState = (typeof VISUAL_PULL_REQUEST_STATES)[number];

export const isVisualPullRequestState = (value: string | null): value is VisualPullRequestState =>
  VISUAL_PULL_REQUEST_STATES.includes(value as VisualPullRequestState);

const PROJECT = VISUAL_PROJECTS[0]!.id;
const DEFAULT_CHECK_LIMIT = 30;
const MINUTE = 60_000;
const ago = (minutes: number) => new Date(VISUAL_NOW - minutes * MINUTE).toISOString();
const commit = (seed: string) => seed.repeat(5);

const BASE = commit("8f31c0d7");
const REVIEWED = commit("5d2c91ae");
const CURRENT = commit("c07e4b63");
const DRAFTED = commit("2b9d04fa");
const REDRAFTED = commit("e6a1705c");
const MERGED = commit("71fe8d2c");

const versionId = (base: string, head: string) => `${base}:${head}`;

function version(head: string, title: string, headRepository = "acme/reports"): Version {
  return { id: versionId(BASE, head), baseSha: BASE, headSha: head, headRepository, title };
}

function pull(
  number: number,
  title: string,
  author: string,
  branch: string,
  head: string,
  more: Partial<Pull> = {},
): Pull {
  const repository = more.repository ?? "acme/reports";
  return {
    repository,
    number,
    title,
    author,
    body: "",
    state: "open",
    draft: false,
    base: { label: "acme:main", ref: "main", repository, sha: BASE },
    head: { label: `acme:${branch}`, ref: branch, repository, sha: head },
    updatedAt: ago(34),
    url: `https://github.com/${repository}/pull/${number}`,
    ...more,
  };
}

const PULLS: readonly Pull[] = [
  pull(
    412,
    "Keep the totals when a report is exported",
    "mira-lindqvist",
    "export-totals",
    CURRENT,
    {
      body: [
        "<!-- Say what changes for the people who use it. -->",
        "## Summary",
        "",
        "Exported reports lost their totals when a report used more than one currency. The file now ends with one total for each of them, in the order in which the currencies first appear.",
        "",
        "- `totals` adds amounts as decimals instead of floating point numbers",
        "- the CSV file states its encoding, which spreadsheets used to guess",
        "- the old single total is gone, nothing else used it",
        "",
        "## Checks",
        "",
        "- [x] Exported a report with three currencies",
        "- [ ] Opened the file in the spreadsheet the finance team uses",
        "",
        '<img width="1240" height="680" alt="The exported file with its three totals" src="https://github.com/user-attachments/assets/2b6f0c9e" />',
        "",
        "Closes #397",
        "See also https://github.com/acme/reports/issues/402",
      ].join("\n"),
    },
  ),
  pull(405, "Group the usage table by project", "tomasz-w", "usage-by-project", REDRAFTED, {
    draft: true,
  }),
  pull(
    398,
    "Read exchange rates from the finance service, and fall back to the last published ones when it cannot be reached",
    "mira-lindqvist",
    "exchange-rates",
    commit("94d3ba08"),
  ),
  pull(77, "Retire the old invoice numbers", "hana-oduya", "retire-numbers", MERGED, {
    repository: "acme/billing",
    state: "closed",
    mergedAt: ago(4_320),
  }),
];

/** One hunk, whose header follows from its lines. An empty one is an unchanged blank line. */
function hunk(before: number, after: number, text: string): string {
  const lines = text
    .replace(/^\n|\n$/g, "")
    .split("\n")
    .map((line) => line || " ");
  const count = (other: string) => lines.filter((line) => !line.startsWith(other)).length;
  return [`@@ -${before},${count("+")} +${after},${count("-")} @@`, ...lines].join("\n");
}

const CHANGED: readonly Pick<ChangedFile, "path" | "previousPath" | "status" | "patch">[] = [
  {
    path: "src/export/totals.ts",
    status: "modified",
    patch: [
      hunk(
        1,
        1,
        `
 import type { Report, Row } from "../report";
+import { addAmounts, type Amount } from "../amount";

-export function totals(rows: readonly Row[]): number {
-  return rows.reduce((sum, row) => sum + row.cost, 0);
-}
+/** One total for each currency the rows use. */
+export function totals(rows: readonly Row[]): readonly Amount[] {
+  const byCurrency = new Map<string, Amount>();
+  for (const { cost } of rows) {
+    const known = byCurrency.get(cost.currency);
+    byCurrency.set(cost.currency, known ? addAmounts(known, cost) : cost);
+  }
+  return [...byCurrency.values()];
+}

 export function heading(report: Report): string {`,
      ),
      hunk(
        24,
        31,
        `
   const { from, to } = report.period;
   return \`\${report.title} (\${from} – \${to})\`;
 }

-export const footerRows = 1;
+export function footerRows(rows: readonly Row[]): number {
+  return Math.max(1, totals(rows).length);
+}`,
      ),
    ].join("\n"),
  },
  {
    path: "src/export/csv.ts",
    status: "modified",
    patch: hunk(
      38,
      38,
      `
 function footer(rows: readonly Row[]): string[] {
-  return ["Total", "", String(totals(rows))];
+  return totals(rows).map(({ currency, amount }) =>
+    ["Total", currency, amount].map(quoted).join(","),
+  );
 }

 export function toCsv(report: Report): string {
   const lines = report.rows.map(line);
-  return [HEADER, ...lines, footer(report.rows).join(",")].join("\\n");
+  if (report.rows.length === 0) return HEADER;
+  // Spreadsheets take a last line without a break for a cut-off file.
+  return [HEADER, ...lines, ...footer(report.rows), ""].join("\\n");
 }

-export const CSV_MIME = "text/csv";
+/** Spreadsheets guess the encoding of a file that does not state it. */
+export const CSV_MIME = "text/csv;charset=utf-8";`,
    ),
  },
  {
    path: "test/export/totals.test.ts",
    status: "added",
    patch: hunk(
      0,
      1,
      `
+import { expect, test } from "vitest";
+import { totals } from "../../src/export/totals";
+
+const row = (currency: string, amount: string) => ({
+  cost: { currency, amount },
+});
+
+test("adds what was paid in one currency", () => {
+  expect(totals([row("EUR", "1.10"), row("EUR", "2.20")])).toEqual([
+    { currency: "EUR", amount: "3.30" },
+  ]);
+});
+
+test("keeps currencies apart", () => {
+  expect(totals([row("EUR", "1.10"), row("USD", "2.20")])).toHaveLength(2);
+});
+
+test("has no total without rows", () => {
+  expect(totals([])).toEqual([]);
+});
+`,
    ),
  },
  {
    path: "src/export/legacyTotals.ts",
    status: "removed",
    patch: hunk(
      1,
      0,
      `
-import type { Row } from "../report";
-
-/** @deprecated The first exports had a single total. */
-export function legacyTotal(rows: readonly Row[]): string {
-  let sum = 0;
-  for (const row of rows) {
-    sum += Number(row.cost);
-  }
-  return sum.toFixed(2);
-}
-`,
    ),
  },
  {
    path: "docs/exports.md",
    previousPath: "docs/export formats.md",
    status: "renamed",
    patch: hunk(
      7,
      7,
      `

 ## CSV

-The last line holds the total. It adds every row, whatever its currency.
+The file ends with one total for each currency, in the order in which the
+currencies first appear.

-An empty report still has a total of 0.
+A report without rows has no totals, so that nobody takes its 0 for a
+price.`,
    ),
  },
  {
    path: "docs/images/totals.png",
    status: "added",
  },
  {
    path: "locales/zh/导出 说明.json",
    status: "modified",
    patch: [
      hunk(
        1,
        1,
        `
 {
-  "total": "合计",
+  "total": "{{currency}} 合计",
   "period": "{{from}} 至 {{to}}"
 }`,
      ),
      "\\ No newline at end of file",
    ].join("\n"),
  },
];

const FILES: readonly ChangedFile[] = CHANGED.map((file) => {
  const count = (sign: string) =>
    file.patch?.split("\n").filter((line) => line.startsWith(sign)).length ?? 0;
  const [additions, deletions] = [count("+"), count("-")];
  return {
    ...file,
    additions,
    deletions,
    changes: additions + deletions,
    sha: commit("3e5f7a91"),
  };
});

const total = (count: (file: ChangedFile) => unknown) =>
  FILES.reduce((sum, file) => sum + Number(count(file)), 0);
const SIZE = {
  changedFiles: FILES.length,
  additions: total(({ additions }) => additions),
  deletions: total(({ deletions }) => deletions),
};

type Check = Work["checks"][number];

const checksOf = (
  head: string,
  ...rows: readonly [name: string, conclusion: string | undefined, status?: string][]
): Check[] =>
  rows.map(([name, conclusion, status = "completed"], index) => ({
    id: 9_000 + index,
    name,
    headSha: head,
    status,
    ...(conclusion && { conclusion }),
    url: `https://github.com/acme/reports/actions/runs/${9_000 + index}`,
  }));

interface Revision {
  version: Version;
  checks: Check[];
  checksPartial?: boolean;
  findings: Finding[];
}

interface Snapshot {
  version: number;
  latest: string;
  following: boolean;
  followError?: string;
  revisions: Revision[];
  discussion: Work["discussion"];
}

const EARLIER_FINDINGS: readonly Finding[] = [
  {
    id: "finding-order",
    path: "src/export/csv.ts",
    side: "RIGHT",
    line: 52,
    summary: "A report without rows still writes an empty total line.",
    decisions: [
      {
        disposition: "accepted",
        reason: "The importer of the finance team reads that line as a payment of 0.",
        at: ago(1_500),
      },
    ],
  },
  {
    id: "finding-rounding",
    path: "src/export/totals.ts",
    side: "RIGHT",
    line: 9,
    summary:
      "The sum goes through floating point, so 0.1 + 0.2 ends up as 0.30000000000000004 in the file. Add the amounts as decimals, the way the invoice totals do.",
    decisions: [],
  },
  {
    id: "finding-docs",
    path: "docs/export formats.md",
    side: "LEFT",
    line: 10,
    summary: "The guide still promises a single total.",
    decisions: [
      {
        disposition: "deferred",
        reason: "Waits for the wording of the new guide.",
        at: ago(1_490),
      },
    ],
  },
];

function reviewedExport(state: VisualPullRequestState | undefined): Snapshot {
  const title = PULLS[0]!.title;
  const first = version(REVIEWED, title);
  const second = version(CURRENT, title);
  const rechecking = state === "rechecking";
  const projectChecks = [
    { name: "Types", command: "npm run check:types", timeoutSeconds: 120 },
    {
      name: "Unit tests",
      command: "npm test -- --run test/export",
      timeoutSeconds: 300,
    },
  ];
  return {
    version: 7,
    latest: second.id,
    following: true,
    revisions: [
      {
        version: first,
        checks: checksOf(REVIEWED, ["build", "success"], ["test (ubuntu)", "failure"]),
        findings: structuredClone([...EARLIER_FINDINGS]),
      },
      {
        version: {
          ...second,
          recheck: {
            previousRevision: first.id,
            status: rechecking ? "pending" : "issues",
            ...(!rechecking && {
              checkedHead: CURRENT,
              completedAt: ago(26),
              diagnostic:
                "src/export/csv.ts:48: trailing whitespace.\n+  return [HEADER, ...lines ",
            }),
            findings: rechecking
              ? []
              : [
                  { finding: "finding-order", sourceRevision: first.id, status: "unchanged" },
                  {
                    finding: "finding-rounding",
                    sourceRevision: first.id,
                    status: "changed",
                    patch: [
                      "diff --git a/src/export/totals.ts b/src/export/totals.ts",
                      "index 3e5f7a9..c07e4b6 100644",
                      "--- a/src/export/totals.ts",
                      "+++ b/src/export/totals.ts",
                      hunk(
                        5,
                        5,
                        `
   const byCurrency = new Map<string, Amount>();
   for (const { cost } of rows) {
     const known = byCurrency.get(cost.currency);
-    byCurrency.set(cost.currency, known ? known + Number(cost) : Number(cost));
+    byCurrency.set(cost.currency, known ? addAmounts(known, cost) : cost);
   }
   return [...byCurrency.values()];`,
                      ),
                      "",
                    ].join("\n"),
                  },
                  {
                    finding: "finding-docs",
                    sourceRevision: first.id,
                    status: "unavailable",
                    decisions: [
                      {
                        disposition: "resolved",
                        reason: "The guide now names one total for each currency.",
                        at: ago(12),
                      },
                    ],
                  },
                ],
            project: {
              environment: "macos-tools-2026-11",
              runner: "sandbox-exec",
              policyDigest: "sha256:4c1f",
              checks: projectChecks.map((check, index) =>
                rechecking
                  ? { ...check, status: "pending" as const }
                  : index === 0
                    ? { ...check, status: "passed" as const, exitCode: 0, durationMillis: 21_400 }
                    : {
                        ...check,
                        status: "failed" as const,
                        exitCode: 1,
                        durationMillis: 48_900,
                        log: [
                          " FAIL  test/export/csv.test.ts > ends with a line break",
                          "AssertionError: expected 'EUR,3.30' to match /\\n$/",
                          "",
                          " Test Files  1 failed | 6 passed (7)",
                          "      Tests  1 failed | 41 passed (42)",
                        ].join("\n"),
                      },
              ),
            },
          },
        },
        checks: rechecking
          ? checksOf(CURRENT, ["build", undefined, "in_progress"], ["lint", undefined, "queued"])
          : checksOf(
              CURRENT,
              ["build", "success"],
              ["lint", "success"],
              ["test (macos)", "success"],
              ["test (ubuntu)", "success"],
              ["test (windows)", "failure"],
              ["docs preview", "skipped"],
              ["bundle size", undefined, "in_progress"],
            ),
        checksPartial: !rechecking,
        findings: [
          {
            id: "finding-encoding",
            path: "src/export/csv.ts",
            side: "RIGHT",
            line: 52,
            summary: "The new encoding also needs the byte order mark, or Excel keeps guessing.",
            decisions: [],
          },
        ],
      },
    ],
    discussion: [
      {
        id: 5_101,
        author: "mira-lindqvist",
        body: "The finance team asked for one total per currency. Is there anything else they import from this file?",
        createdAt: ago(1_600),
        updatedAt: ago(1_600),
        receivedAtRevision: first.id,
        url: "https://github.com/acme/reports/pull/412#issuecomment-5101",
      },
      {
        id: 5_102,
        author: "bundle-report",
        body: "Bundle size: 214.3 kB (+0.4 kB).",
        createdAt: ago(1_580),
        updatedAt: ago(1_580),
        receivedAtRevision: first.id,
        url: "https://github.com/acme/reports/pull/412#issuecomment-5102",
      },
      {
        id: 5_102,
        author: "bundle-report",
        body: [
          "<!-- bundle-report: 5102 -->",
          "Bundle size: **214.6 kB** (+0.7 kB).",
          "",
          "<details><summary>Largest changes</summary>",
          "",
          "| File | Before | After |",
          "| --- | ---: | ---: |",
          "| `export/csv.js` | 3.1 kB | 3.6 kB |",
          "| `export/totals.js` | 0.9 kB | 1.2 kB |",
          "| `export/legacyTotals.js` | 0.1 kB | – |",
          "",
          "</details>",
        ].join("\n"),
        createdAt: ago(1_580),
        updatedAt: ago(40),
        receivedAtRevision: second.id,
        url: "https://github.com/acme/reports/pull/412#issuecomment-5102",
      },
      {
        id: 5_117,
        author: "hana-oduya",
        body: "> Is there anything else they import from this file?\n\nTheir importer also reads the period from the file name.\nThat one stays as it is, so nothing to do here.",
        createdAt: ago(35),
        updatedAt: ago(35),
        receivedAtRevision: second.id,
        url: "https://github.com/acme/reports/pull/412#issuecomment-5117",
      },
    ],
  };
}

function archivedWork(state: VisualPullRequestState | undefined): Map<string, Snapshot> {
  const drafted = version(DRAFTED, PULLS[1]!.title);
  const merged = version(MERGED, PULLS[3]!.title, "acme/billing");
  return new Map([
    ["acme/reports#412", reviewedExport(state)],
    [
      "acme/reports#405",
      {
        version: 2,
        latest: drafted.id,
        following: false,
        revisions: [
          {
            version: drafted,
            checks: checksOf(DRAFTED, ["build", "success"], ["lint", "success"]),
            findings: [],
          },
        ],
        discussion: [],
      },
    ],
    [
      "acme/billing#77",
      {
        version: 3,
        latest: merged.id,
        following: true,
        followError: "Could not check the followed pull request.",
        revisions: [{ version: merged, checks: [], findings: [] }],
        discussion: [],
      },
    ],
  ]);
}

const refuse = visualPluginRefusal(VISUAL_PULL_REQUESTS_BINDING);
const reviewKey = ({ repository, number }: Pick<Link, "repository" | "number">) =>
  `${repository.toLowerCase()}#${String(number)}`;

export class VisualPullRequests {
  #links: { links: Link[]; revision: number };
  readonly #works: Map<string, Snapshot>;
  readonly #pushed = new Set<string>();
  #command: "conflict" | "lost" | undefined;

  constructor(
    private readonly state: VisualPullRequestState | undefined,
    private readonly changed: () => void,
  ) {
    this.#command = state === "conflict" || state === "lost" ? state : undefined;
    this.#works = archivedWork(state);
    if (state === "moved") this.#pushed.add(reviewKey(PULLS[0]!));
    this.#links = {
      revision: 4,
      links:
        state === "empty" ? [] : PULLS.map(({ repository, number }) => ({ repository, number })),
    };
  }

  call({ operation, input }: CallPluginRequest): MethodOutputs[keyof MethodOutputs] {
    switch (operation) {
      case METHODS.links: {
        const { projectId } = input as MethodInputs[typeof METHODS.links];
        return structuredClone(projectId === PROJECT ? this.#links : { links: [], revision: 0 });
      }
      case METHODS.pull:
        return { ...structuredClone(this.#pull(input as Link, operation)), ...SIZE };
      case METHODS.files:
        this.#pull(input as Link, operation);
        return {
          files: structuredClone(FILES),
          limitReached: false,
        } as MethodOutputs[typeof METHODS.files];
      case METHODS.work: {
        const target = input as Link;
        return this.#view(this.#pull(target, operation), target.revision, operation);
      }
      case METHODS.checkout:
        return { review: { repository: "acme/reports", number: 412, title: PULLS[0]!.title } };
      case METHODS.checkRuns:
        return this.#checkRuns(input as MethodInputs[typeof METHODS.checkRuns]);
      case METHODS.setLinks:
      case METHODS.update:
      case METHODS.publish:
        return this.#settle(operation, input);
      default:
        throw new Error(`Visual pull requests have no response for "${operation}"`);
    }
  }

  #settle(
    operation: typeof METHODS.setLinks | typeof METHODS.update | typeof METHODS.publish,
    input: unknown,
  ) {
    const command = this.#command;
    this.#command = undefined;
    if (command === "conflict") {
      if (operation === METHODS.publish) this.#pushed.add(reviewKey(input as Link));
      this.#links.revision += 1;
      for (const work of this.#works.values()) {
        work.version += 1;
      }
    }
    const result =
      operation === METHODS.setLinks
        ? this.#save(input as MethodInputs[typeof METHODS.setLinks])
        : operation === METHODS.update
          ? this.#update(input as Change)
          : this.#publish(input as MethodInputs[typeof METHODS.publish]);
    if (command === "lost") throw new VisualLostReply({ output: result });
    return result;
  }

  #save({ links, revision }: MethodInputs[typeof METHODS.setLinks]) {
    if (Number(revision) !== this.#links.revision) {
      return refuse(
        "conflict",
        "github: saved pull requests changed since they were opened",
        METHODS.setLinks,
      );
    }
    this.#links = {
      revision: this.#links.revision + 1,
      links: links.map((link) => ({ ...link, repository: link.repository.toLowerCase() })),
    };
    return structuredClone(this.#links);
  }

  #pull(target: Pick<Link, "repository" | "number">, operation: string): Pull {
    if (this.state === "unauthorized") {
      return refuse("unauthorized", "github: credential was rejected", operation);
    }
    const key = reviewKey(target);
    const found = PULLS.find((candidate) => reviewKey(candidate) === key);
    if (!found || (this.state === "missing" && key === "acme/reports#398")) {
      return refuse(
        "not_found",
        "github: resource is absent or not visible to this credential",
        operation,
      );
    }
    if (this.#pushed.has(key)) {
      return { ...found, head: { ...found.head, sha: "3e91c05a".repeat(5) } };
    }
    return found;
  }

  #view(pull: Pull, revision: string | undefined, operation: string): Work {
    const { repository, number, url } = pull;
    const work = this.#works.get(reviewKey(pull));
    const at = work?.revisions.findIndex(({ version }) => version.id === (revision || work.latest));
    if (revision && (at === undefined || at < 0)) {
      return refuse("not_found", "github: review revision was not observed", operation);
    }
    const selected = work?.revisions[at ?? -1];
    const recheck = selected?.version.recheck;
    const sources = new Map(
      work?.revisions.flatMap(({ findings }) => findings.map((finding) => [finding.id, finding])),
    );
    const previous = work?.revisions[(at ?? 0) - 1];
    return structuredClone({
      repository,
      number,
      url,
      version: work?.version ?? 0,
      currentHead: pull.head.sha,
      ...(work && { latest: work.latest }),
      following: work?.following ?? false,
      ...(work?.followError && { followError: work.followError }),
      ...(selected && { selected: selected.version }),
      versions: work?.revisions.map(({ version }) => version) ?? [],
      checks: selected?.checks ?? [],
      checksPartial: selected?.checksPartial ?? false,
      findings: selected?.findings ?? [],
      needsRecheck: recheck?.findings.length
        ? recheck.findings.flatMap(({ finding }) => sources.get(finding) ?? [])
        : (previous?.findings ?? []),
      discussion: work?.discussion ?? [],
    });
  }

  #update(change: Change): Work {
    const pull = this.#pull(change, METHODS.update);
    const key = reviewKey(pull);
    const known = this.#works.get(key);
    if (Number(change.expectedVersion) !== (known?.version ?? 0)) {
      return refuse(
        "conflict",
        "github: review work changed since it was inspected",
        METHODS.update,
      );
    }
    const work = known ?? {
      version: 0,
      latest: "",
      following: false,
      revisions: [],
      discussion: [],
    };
    this.#works.set(key, work);
    let revision = work.revisions.find(({ version }) => version.id === change.revision);
    if (!revision) {
      const id = versionId(pull.base.sha, pull.head.sha);
      revision = work.revisions.find(({ version }) => version.id === id);
      if (!revision) {
        revision = {
          version: version(pull.head.sha, pull.title, pull.head.repository),
          checks: checksOf(pull.head.sha, ["build", "success"], ["lint", undefined, "queued"]),
          findings: [],
        };
        work.revisions.push(revision);
      }
      work.latest = id;
    }
    if (change.finding) {
      revision.findings.push({ ...change.finding, id: crypto.randomUUID(), decisions: [] });
    } else if (change.decision) {
      this.#decide(revision, change.decision);
    } else if (change.follow !== undefined) {
      work.following = change.follow;
      delete work.followError;
    }
    work.version += 1;
    this.changed();
    return this.#view(pull, revision.version.id, METHODS.update);
  }

  #decide(
    { findings, version: { recheck } }: Revision,
    { finding, disposition, reason }: NonNullable<Change["decision"]>,
  ) {
    const target =
      findings.find(({ id }) => id === finding) ??
      recheck?.findings.find((candidate) => candidate.finding === finding);
    if (!target) {
      return refuse(
        "not_found",
        "github: finding is absent from the inspected revision",
        METHODS.update,
      );
    }
    (target.decisions ??= []).push({
      disposition,
      reason,
      at: new Date(VISUAL_NOW).toISOString(),
    });
  }

  #publish(input: MethodInputs[typeof METHODS.publish]): MethodOutputs[typeof METHODS.publish] {
    if (this.state === "unconfirmed") {
      throw new VisualRefusal("outcome_unknown", "github: the connection closed", true);
    }
    const { head, url } = this.#pull(input, METHODS.publish);
    if (input.commitId !== head.sha) {
      return refuse(
        "conflict",
        "github: pull request head changed since the review was inspected",
        METHODS.publish,
      );
    }
    return {
      id: 88_214,
      author: "you",
      body: input.body ?? "",
      commitId: input.commitId,
      state: "COMMENTED",
      submittedAt: new Date(VISUAL_NOW).toISOString(),
      url: `${url}#pullrequestreview-88214`,
    };
  }

  #checkRuns({
    ref,
    limit = DEFAULT_CHECK_LIMIT,
  }: MethodInputs[typeof METHODS.checkRuns]): MethodOutputs[typeof METHODS.checkRuns] {
    const checks = [...this.#works.values()]
      .flatMap(({ revisions }) => revisions)
      .find(({ version }) => version.headSha === ref)?.checks;
    return {
      checkRuns: (checks ?? []).slice(0, Number(limit)).map((check) => ({
        ...check,
        annotationsCount: 0,
        summary: "",
        text: "",
        title: "",
      })),
    };
  }
}
