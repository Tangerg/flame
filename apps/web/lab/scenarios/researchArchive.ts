import type { CallPluginRequest } from "@flame/runtime-client/wire";
import { passageText } from "@flame/ui";
import { METHODS } from "../../../../plugins/knowledgebase/component/methods";
import type {
  Citation,
  ClaimText,
  Input,
  Material,
  Output,
  PDFSource,
  Work,
} from "../../../../plugins/knowledgebase/component/operations";
import { VISUAL_NOW } from "./agentFixtureFacts";
import { REPORT, REPORT_PAGES } from "./annualReport";
import { DOCUMENTS } from "./documentArchive";
import { VISUAL_DOCUMENTS_BINDING, VISUAL_RESEARCH_BINDING } from "./componentSnapshots";
import { VisualLostReply, visualPluginRefusal, VisualRefusal } from "./visualRefusal";

const VISUAL_RESEARCH_STATES = [
  "empty",
  // Another embedding model was chosen after the materials were indexed.
  "unindexed",
  // What asks for an embedding meets.
  "modelless",
  "failing",
  // What the first command meets.
  "conflict",
  "lost",
  "pages",
  "gaps",
  "duplicates",
  "correction",
  "other-page",
  "new-pdf",
  "page-retry",
  // The deliverables cannot be read.
  "unread",
] as const;
export type VisualResearchState = (typeof VISUAL_RESEARCH_STATES)[number];

export const isVisualResearchState = (value: string | null): value is VisualResearchState =>
  VISUAL_RESEARCH_STATES.includes(value as VisualResearchState);

const refuse = visualPluginRefusal(VISUAL_RESEARCH_BINDING);
const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
const HOUR = 3_600_000;
const PROJECT = "project-reports";
const DELIVERABLES = VISUAL_DOCUMENTS_BINDING.installationId;

const AGREEMENT = `# Service agreement

Between Northwind Hosting GmbH ("the Provider") and Contoso Ltd. ("the Customer").

## 1. Services

1.1 The Provider runs the Customer's databases in two data centres in the European Union.
1.2 A failure of one data centre must not interrupt the service for more than five minutes.
1.3 The Provider keeps a copy of all data for 35 days. The Customer can ask for any day of them.

## 2. Availability and support

2.1 The service is available for 99.95 % of each calendar month.
2.2 Planned maintenance is announced seven days ahead and does not count as downtime.
2.3 The Provider answers and solves problems within these times:

Priority   First answer   Work starts   Solved within
P1         30 minutes     at once       8 hours
P2         2 hours        4 hours       1 working day
P3         1 day          2 days        10 working days

2.4 The Customer decides about the priority. The Provider may ask for a lower one and explains why.

## 3. Prices

3.1 The prices in annex A apply for twelve months from the start of this agreement.
3.2 The Provider may change its prices once a year. It announces a change in writing at least 90 days before it applies. Without an announcement in time, the old prices go on for another twelve months.
3.3 A change of more than 5 % allows the Customer to end the agreement early, on the day the new prices apply.
3.4 Storage above the agreed volume is charged by the started terabyte. The Provider tells the Customer when 80 % of the volume is used.

## 4. Data

4.1 All data belongs to the Customer. The Provider works with it only as this agreement says.
4.2 At the end of the agreement the Provider hands over all data in a documented format within 14 days and deletes its own copies within another 30 days.
4.3 Other companies may work with the data only after the Customer has agreed in writing.

## 5. Term

5.1 The agreement starts on 1 January 2026 and runs for 36 months.
5.2 It goes on for another twelve months at a time, unless one side ends it 180 days before the end.
5.3 Both sides may end it at once for a serious reason, such as a loss of data or three months below the promised availability.
`;

// Without clause 1.3 everything below it stands a line higher.
const EARLIER_AGREEMENT = AGREEMENT.replace(/^1\.3 .*\n/m, "")
  .replace(
    "P1         30 minutes     at once       8 hours",
    "P1         30 minutes     at once       4 hours",
  )
  .replace("99.95 %", "99.9 %");

const MINUTES = `Pricing review, 12 November 2026

Present: Ada Okafor, Jonas Weber, Mei Tan, Sofia Rossi

1. Where the plans stand
2. What happens to customers on the old plan
3. Open points\f2. What happens to customers on the old plan

Customers on the old plan keep their price until 31 December 2027.
Afterwards they move to the Team plan at the price of that day.
Whoever moves earlier gets the first three months free.

Jonas warns that 214 customers pay less today than their usage costs us.
Mei will write to the twenty largest of them before the announcement.\f3. Open points

- Who tells the resellers? Sofia, by 1 December.
- The invoices have to name the plan and the period. Finance needs that before January.
- A calculator for the website would help. Nobody has time for it before March.
`;

const RETENTION = `数据保留规定

一、适用范围
本规定适用于所有客户数据、账单数据和日志。

二、保留期限
1. 账单数据自开票之日起保留十年。
2. 访问日志保留九十天，之后自动删除。
3. 客户要求删除账户后，个人数据在三十天内删除；依法必须保留的除外。

三、例外
涉及争议或审计的数据，在事项结束前不得删除。由法务部门书面确认后方可恢复正常期限。
`;

const GLOSSARY = `Plan: what a customer pays for in a period.
Period: a calendar month, or twelve of them in a yearly plan.
Seat: a person who can sign in. A person in two teams takes one seat.
Usage: what is counted during the period, such as runs and storage.
Credit note: an invoice below zero. It names the invoice it corrects.
`;

const TICKETS = Array.from(
  { length: 1900 },
  (_, index) =>
    `${String(48_000 + index)}  P${String((index % 3) + 1)}  ${
      ["login fails", "slow export", "wrong invoice", "storage nearly full"][index % 4]
    }, solved after ${String((index * 7) % 46)} h`,
).join("\n");

interface Kept {
  readonly id: string;
  title: string;
  source: string;
  project: string | undefined;
  space: string;
  pdf?: PDFSource & { gaps?: number[] };
  /** Every version, the newest one last. */
  readonly texts: string[];
}

const material = (
  id: string,
  title: string,
  source: string,
  texts: string[],
  more: Partial<Kept> = {},
): Kept => ({ id, title, source, project: PROJECT, space: "new", texts, ...more });

const materials = (): Kept[] => [
  material("agreement", "Service agreement with Northwind", "service-agreement.md", [
    EARLIER_AGREEMENT,
    AGREEMENT,
  ]),
  material("minutes", "Pricing review, 12 November", "pricing-review-2026-11.txt", [MINUTES]),
  material("report", "Annual report 2025", "Annual report 2025", [REPORT], {
    pdf: {
      installationId: DELIVERABLES,
      id: "a".repeat(64),
      revision: "b".repeat(64),
      render: "c".repeat(64),
      gaps: [3, 7],
    },
  }),
  material("retention", "数据保留规定", "数据保留规定.md", [RETENTION]),
  material("tickets", "Support tickets 2026, export", "tickets-2026.txt", [TICKETS]),
  material("glossary", "Billing terms", "billing-terms.md", [GLOSSARY], { project: undefined }),
];

interface KeptClaim {
  readonly id: string;
  readonly revision: number;
  readonly statement: string;
  readonly reason: string;
  readonly acceptedAt: string;
  readonly citations: readonly Citation[];
}

const cite = (
  documentId: string,
  revision: number,
  page: number,
  firstLine: number,
  lastLine = firstLine,
  columns: Pick<Citation, "firstColumn" | "lastColumn"> = {},
): Citation => ({ documentId, revision, page, firstLine, lastLine, ...columns });

const lineOf = (text: string, start: string) =>
  text.split("\n").findIndex((line) => line.startsWith(start)) + 1;

/** A part of a line, by its words. */
function citeWords(documentId: string, revision: number, text: string, words: string): Citation {
  const lines = text.split("\n");
  const line = lines.findIndex((line) => line.includes(words));
  const firstColumn = [...lines[line]!.slice(0, lines[line]!.indexOf(words))].length + 1;
  const lastColumn = firstColumn + [...words].length - 1;
  return cite(documentId, revision, 1, line + 1, line + 1, { firstColumn, lastColumn });
}

const accepted = (hoursAgo: number) => new Date(VISUAL_NOW - hoursAgo * HOUR).toISOString();

const claims = (): KeptClaim[] => [
  {
    id: "claim-notice",
    revision: 1,
    statement: "Northwind may change its prices once a year.",
    reason: "Clause 3.2 says so.",
    acceptedAt: accepted(24 * 11),
    citations: [cite("agreement", 1, 1, lineOf(EARLIER_AGREEMENT, "3.2"))],
  },
  {
    id: "claim-notice",
    revision: 2,
    statement: "Northwind has to announce a price change at least 90 days before it applies.",
    reason:
      "Clause 3.2 says so in plain words. Clause 3.3 only adds a right to leave and does not shorten the time.",
    acceptedAt: accepted(20),
    citations: [
      citeWords(
        "agreement",
        2,
        AGREEMENT,
        "It announces a change in writing at least 90 days before it applies.",
      ),
      cite("agreement", 2, 1, lineOf(AGREEMENT, "3.3")),
    ],
  },
  {
    id: "claim-priority",
    revision: 1,
    statement: "The customer sets the priority of a support request.",
    reason: "Clause 2.4 only allows the provider to request a lower priority.",
    acceptedAt: accepted(24 * 8),
    citations: [cite("agreement", 1, 1, lineOf(EARLIER_AGREEMENT, "2.4"))],
  },
  {
    id: "claim-outage",
    revision: 1,
    statement: "An outage of the highest priority is solved within four hours.",
    reason: "The table in clause 2.3 gives the time for P1.",
    acceptedAt: accepted(24 * 9),
    citations: [
      cite(
        "agreement",
        1,
        1,
        lineOf(EARLIER_AGREEMENT, "Priority"),
        lineOf(EARLIER_AGREEMENT, "P1"),
      ),
      cite("agreement", 1, 1, lineOf(EARLIER_AGREEMENT, "2.4")),
    ],
  },
  {
    id: "claim-old-plan",
    revision: 1,
    statement: "Customers on the old plan keep their price until the end of 2027.",
    reason: "This is what the pricing review decided. The date is the last day of the year.",
    acceptedAt: accepted(24 * 12),
    citations: [cite("minutes", 1, 2, 3, 4)],
  },
  {
    id: "claim-asia",
    revision: 1,
    statement: "Two customers in Singapore make up most of the growth in Asia.",
    reason: "Page 5 names them as the cause and gives the growth without them.",
    acceptedAt: accepted(24 * 15),
    citations: [cite("report", 1, 5, 3, 7), cite("report", 1, 5, 9)],
  },
  {
    id: "claim-withheld",
    revision: 1,
    statement: "Withheld",
    reason: "Withheld",
    acceptedAt: accepted(24 * 30),
    citations: [cite("offer-that-is-gone", 1, 1, 4)],
  },
];

interface KeptWork {
  readonly id: string;
  readonly revision: number;
  readonly title: string;
  readonly method: { name: string; instructions: string };
  readonly claims: readonly { id: string; revision: number }[];
  readonly artifact: { installationId: string; id: string; revision: string };
}

const COMPARE = {
  name: "Compare two contracts",
  instructions: `Read both contracts from start to end before you write anything down.
Put every term that costs money or time into one table, with the clause it comes from.
Mark what one contract leaves out. Do not fill such a gap with what is usual.
End with the three differences that matter most to the customer.`,
};

const works = (): KeptWork[] => [
  {
    id: "work-comparison",
    revision: 3,
    title: "Hosting offers compared for 2027",
    method: COMPARE,
    claims: [
      { id: "claim-notice", revision: 2 },
      { id: "claim-old-plan", revision: 1 },
    ],
    artifact: { installationId: DELIVERABLES, id: "d".repeat(64), revision: "1".repeat(64) },
  },
  {
    id: "work-briefing",
    revision: 1,
    title: "Briefing for the board: what an outage costs",
    method: {
      name: "Briefing on one page",
      instructions: "One page. The number first, then where it comes from, then what to decide.",
    },
    claims: [
      { id: "claim-notice", revision: 1 },
      { id: "claim-outage", revision: 1 },
    ],
    artifact: { installationId: DELIVERABLES, id: "e".repeat(64), revision: "2".repeat(64) },
  },
  {
    id: "work-withheld",
    revision: 1,
    title: "Withheld",
    method: COMPARE,
    claims: [{ id: "claim-withheld", revision: 1 }],
    artifact: { installationId: DELIVERABLES, id: "f".repeat(64), revision: "3".repeat(64) },
  },
];

const pagesOf = (text: string) => text.replace(/\f$/, "").split("\f");

/** Plays the backend of the knowledge base. */
export class VisualResearch {
  readonly #documents = new Map(DOCUMENTS.map(({ id, title, head }) => [id, { title, head }]));
  readonly #materials: Kept[];
  /** Every version of a claim, the newest one last. */
  readonly #claims: KeptClaim[];
  readonly #works: KeptWork[];
  #mishap: VisualResearchState | undefined;

  constructor(
    private readonly state: VisualResearchState | undefined,
    private readonly changed: () => void,
  ) {
    const isEmpty = state === "empty";
    this.#materials = isEmpty ? [] : materials();
    this.#claims = isEmpty ? [] : claims();
    this.#works = isEmpty ? [] : works();
    this.#mishap = state;
    if (state === "duplicates") {
      const report = this.#materials.find(({ id }) => id === "report")!;
      for (const id of ["orders-2025-a", "orders-2025-b"]) {
        this.#materials.push(
          material(id, "Order summary", "Order summary", [REPORT], { pdf: { ...report.pdf! } }),
        );
      }
    }
    if (state === "gaps") {
      const report = this.#materials.find(({ id }) => id === "report")!;
      const gaps = [2, 3, 4, 7, 9, 10, 11, 12];
      report.pdf!.gaps = gaps;
      const pages = REPORT_PAGES.map((text, index) => (gaps.includes(index + 1) ? "" : text));
      report.texts[0] = `${pages.join("\f")}\f`;
    }
    if (state === "unindexed") {
      for (const kept of this.#materials) {
        kept.space = "old";
      }
    }
  }

  async call(request: CallPluginRequest): Promise<unknown> {
    // On the wire an absent member is not there at all.
    return JSON.parse(JSON.stringify(await this.#answer(request)));
  }

  #answer({ operation, input }: CallPluginRequest): unknown {
    switch (operation) {
      case METHODS.materials:
        return this.#list(input as Input<"materials">);
      case METHODS.material:
        return this.#read(input as Input<"material">);
      case METHODS.search:
        return this.#search(input as Input<"search">);
      case METHODS.review:
        return this.#review(input as Input<"review">);
      case METHODS.claim: {
        const { id, revision } = input as Input<"claim">;
        return this.#claim(id, revision);
      }
      case METHODS.work:
        return this.#work((input as Input<"work">).id);
      case METHODS.importText:
        return this.#command(operation, () => {
          this.#embed(operation);
          return this.#import(input as Input<"importText">);
        });
      case METHODS.importPDF:
        return this.#command(operation, () => {
          this.#embed(operation);
          return this.#importPDF(input as Input<"importPDF">);
        });
      case METHODS.correctPage:
        return this.#command(operation, () => {
          this.#embed(operation);
          return this.#correct(input as Input<"correctPage">);
        });
      case METHODS.reindex:
        return this.#command(operation, () => {
          this.#embed(operation);
          const kept = this.#find((input as Input<"reindex">).id, operation);
          kept.texts.push(kept.texts.at(-1)!);
          kept.space = "new";
          return this.#header(kept);
        });
      case METHODS.move:
        return this.#command(operation, () => {
          const move = input as Input<"move">;
          const kept = this.#current(move, operation);
          kept.project = move.targetProject;
          kept.texts.push(kept.texts.at(-1)!);
          return this.#header(kept);
        });
      case METHODS.remove:
        return this.#command(operation, () => {
          const kept = this.#current(input as Input<"remove">, operation);
          this.#materials.splice(this.#materials.indexOf(kept), 1);
          return true;
        });
      case METHODS.acceptClaim:
        return this.#command(operation, () => this.#acceptClaim(input as Input<"acceptClaim">));
      case METHODS.acceptWork:
        return this.#command(operation, () => this.#acceptWork(input as Input<"acceptWork">));
      default:
        throw new Error(`Visual research has no response for "${operation}"`);
    }
  }

  async #command(operation: string, act: () => unknown) {
    await wait(operation === METHODS.acceptClaim ? 300 : 900);
    const mishap = this.#mishap;
    if (mishap === "conflict" || mishap === "lost") this.#mishap = undefined;
    if (mishap === "conflict") {
      return refuse("revision_conflict", "knowledge base: document revision changed", operation);
    }
    const receipt = act();
    this.changed();
    if (mishap === "lost") throw new VisualLostReply({ output: receipt });
    return receipt;
  }

  #embed(operation: string) {
    if (this.state === "modelless") {
      refuse("model_role_unconfigured", "no embedding model is configured", operation);
    }
    if (this.state === "failing") {
      refuse(
        "embedding_failed",
        "knowledge base: the embedding model did not answer: 429",
        operation,
      );
    }
  }

  #find(id: string, operation: string): Kept {
    const kept = this.#materials.find((kept) => kept.id === id);
    if (!kept || (kept.project && kept.project !== PROJECT)) {
      return refuse("not_found", "knowledge base: document not found", operation);
    }
    return kept;
  }

  #current({ id, expectedRevision }: { id: string; expectedRevision: number }, operation: string) {
    const kept = this.#find(id, operation);
    if (kept.texts.length !== expectedRevision) {
      return refuse("revision_conflict", "knowledge base: document revision changed", operation);
    }
    return kept;
  }

  #header({ id, title, source, project, space, pdf, texts }: Kept, revision = texts.length) {
    return { id, title, source, project, space, pdf, revision, chunks: 4 };
  }

  #list({ project }: Input<"materials">): Material[] {
    return this.#materials
      .filter((kept) => !kept.project || kept.project === project)
      .map((kept) => {
        const missing = pagesOf(kept.texts.at(-1)!).flatMap((text, index) =>
          text.trim() ? [] : [index + 1],
        );
        return {
          ...this.#header(kept),
          ...(kept.pdf && missing.length > 0 && { missingPdfPages: missing }),
        };
      });
  }

  async #read({ id, revision, page = 1 }: Input<"material">): Promise<Output<"material">> {
    const slow = this.state === "pages" && id === "report" && page === 4;
    await wait(slow ? 2400 : 150);
    if (slow && this.#mishap === "pages") {
      this.#mishap = undefined;
      throw new VisualRefusal("unavailable", "The page could not be read.");
    }
    const kept = this.#find(id, METHODS.material);
    if (
      this.#mishap === "page-retry" &&
      kept.id === "report" &&
      kept.texts.length > 1 &&
      !revision
    ) {
      this.#mishap = undefined;
      throw new VisualRefusal("unavailable", "The current page could not be read.");
    }
    const text = kept.texts[(revision ?? kept.texts.length) - 1];
    const pages = pagesOf(text ?? "");
    if (text === undefined || page > pages.length) {
      return refuse("not_found", "knowledge base: document not found", METHODS.material);
    }
    return {
      document: this.#header(kept, revision),
      page,
      pages: pages.length,
      pageLines: pages[page - 1]!.split("\n").length,
      text: pages[page - 1]!,
    };
  }

  async #search({ query, limit, project }: Input<"search">): Promise<Output<"search">> {
    await wait(700);
    this.#embed(METHODS.search);
    const shown = this.#materials.filter((kept) => !kept.project || kept.project === project);
    if (shown.some(({ space }) => space !== "new")) {
      return refuse(
        "embedding_space_changed",
        "knowledge base: embedding space changed; reindex the documents",
        METHODS.search,
      );
    }
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    return shown
      .flatMap((kept) =>
        pagesOf(kept.texts.at(-1)!).flatMap((text, page) =>
          text.split("\n").flatMap((line, index) =>
            // A long line falls into several parts, as it does in the index.
            [...line.matchAll(/[^.。]+[.。]?\s*/g)].map(([part], chunk, parts) => ({
              document: this.#header(kept),
              chunk,
              start: {
                page: page + 1,
                line: index + 1,
                column: [...line.slice(0, parts[chunk]!.index)].length + 1,
              },
              text: part,
              score: words.filter((word) => part.toLowerCase().includes(word)).length,
            })),
          ),
        ),
      )
      .filter(({ score }) => score > 0)
      .toSorted((left, right) => right.score - left.score)
      .slice(0, limit);
  }

  #import({ content, expectedRevision }: Input<"importText">) {
    const { id, title, source, text, project } = content;
    const known = this.#materials.find((kept) => kept.id === id);
    if ((known?.texts.length ?? 0) !== expectedRevision) {
      return refuse(
        "revision_conflict",
        "knowledge base: document revision changed",
        METHODS.importText,
      );
    }
    if (known) {
      Object.assign(known, { title, source, space: "new" });
      known.texts.push(text);
      return this.#header(known);
    }
    const kept = material(id, title, source, [text], { project });
    this.#materials.push(kept);
    return this.#header(kept);
  }

  #importPDF({ id, source, firstPageText, expectedRevision }: Input<"importPDF">) {
    if (source.render === "0".repeat(64) && !firstPageText) {
      return refuse(
        "pdf_text_required",
        "knowledge base: enter text for the first page of this PDF",
        METHODS.importPDF,
      );
    }
    const known = this.#materials.find((kept) => kept.id === id);
    if ((known?.texts.length ?? 0) !== expectedRevision) {
      return refuse(
        "revision_conflict",
        "knowledge base: document revision changed",
        METHODS.importPDF,
      );
    }
    const title = this.#documents.get(source.id)?.title ?? "Quarterly report, Q3 2026";
    const kept = known ?? material(id, title, title, []);
    kept.pdf = source;
    kept.texts.push(firstPageText ? `${firstPageText}\f\f` : REPORT);
    if (!known) this.#materials.push(kept);
    return this.#header(kept);
  }

  #correct(input: Input<"correctPage">) {
    const { page, text } = input;
    const kept = this.#current(input, METHODS.correctPage);
    const pages = pagesOf(kept.texts.at(-1)!);
    const change = this.#mishap;
    if (
      change === "correction" ||
      change === "other-page" ||
      change === "new-pdf" ||
      change === "page-retry"
    ) {
      if (change === "new-pdf" && kept.pdf) {
        kept.pdf.render = "d".repeat(64);
      } else {
        const index = change === "other-page" ? page % pages.length : page - 1;
        pages[index] = "Net revenue reached EUR 91.1 million, up 14.6 %.";
      }
      kept.texts.push(`${pages.join("\f")}\f`);
      if (change !== "page-retry") {
        this.#mishap = undefined;
        this.changed();
      }
      return refuse(
        "revision_conflict",
        "knowledge base: document revision changed",
        METHODS.correctPage,
      );
    }
    pages[page - 1] = text;
    kept.texts.push(`${pages.join("\f")}\f`);
    return this.#header(kept);
  }

  #heads() {
    return [...new Map(this.#claims.map((claim) => [claim.id, claim])).values()];
  }

  #excerpt({ documentId, page, ...passage }: Citation, revision?: number) {
    const kept = this.#materials.find(({ id }) => id === documentId);
    if (!kept || (kept.project && kept.project !== PROJECT)) return;
    const text = kept.texts[(revision ?? kept.texts.length) - 1] ?? "";
    return { kept, text: passageText(pagesOf(text)[page - 1] ?? "", passage) };
  }

  #review(input: Input<"review">): Output<"review"> {
    const materials = this.#list(input);
    if (input.project !== PROJECT) return { materials, claims: [], works: [], unread: 0 };
    const claims = this.#heads().map(({ id, revision }) => {
      const { state, statement } = this.#claim(id, revision);
      return { id, revision, state, statement };
    });
    if (this.state === "unread")
      return { materials, claims, works: [], unread: this.#works.length };
    const works = this.#works.map(({ id }) => {
      const { revision, methodVersion, title, method, evidence, changes } = this.#work(id);
      return {
        id,
        revision,
        methodVersion,
        title,
        methodName: method?.name,
        documentTitle: evidence?.title,
        changes,
      };
    });
    return { materials, claims, works, unread: 0 };
  }

  #claim(id: string, revision?: number): ClaimText {
    const claim = this.#claims.findLast(
      (claim) => claim.id === id && (revision === undefined || claim.revision === revision),
    );
    if (!claim) return refuse("not_found", "knowledge base: document not found", METHODS.claim);
    const evidence = claim.citations.map((citation) => {
      const before = this.#excerpt(citation, citation.revision);
      const after = this.#excerpt(citation);
      return (
        before &&
        after && {
          ...citation,
          title: before.kept.title,
          source: before.kept.source,
          excerpt: before.text ?? "",
          needsRecheck: before.text !== after.text,
        }
      );
    });
    const known = {
      id,
      revision: claim.revision,
      acceptedAt: claim.acceptedAt,
      superseded: this.#claims.some((other) => other.id === id && other.revision > claim.revision),
    };
    const shown = evidence.filter((item) => item !== undefined);
    if (shown.length < evidence.length) return { ...known, state: "unavailable", evidence: [] };
    return {
      ...known,
      statement: claim.statement,
      reason: claim.reason,
      state: shown.some(({ needsRecheck }) => needsRecheck) ? "recheck" : "current",
      evidence: shown,
    };
  }

  #work(id: string): Work {
    if (this.state === "unread") {
      throw new VisualRefusal("unavailable", "The deliverables did not answer.");
    }
    const work = this.#works.find((work) => work.id === id);
    if (!work) return refuse("not_found", "knowledge base: document not found", METHODS.work);
    const claims = work.claims.map(({ id, revision }) => this.#claim(id, revision));
    const known = { id, revision: work.revision, methodVersion: "0".repeat(64), claims };
    if (claims.some(({ state }) => state === "unavailable")) {
      return { ...known, title: "", state: "recheck", changes: ["withheld"] };
    }
    const document = this.#documents.get(work.artifact.id);
    const changes: Work["changes"] = [];
    if (!document) changes.push("gone");
    else if (document.head !== work.artifact.revision) changes.push("document");
    if (claims.some(({ state, superseded }) => superseded || state !== "current")) {
      changes.push("claims");
    }
    return {
      ...known,
      title: work.title,
      method: work.method,
      state: changes.length ? "recheck" : "current",
      changes,
      ...(document && {
        artifact: work.artifact,
        evidence: { available: true, ...document },
      }),
    };
  }

  #acceptClaim({
    id,
    expectedRevision,
    statement,
    reason,
    citations,
  }: Input<"acceptClaim">): Output<"acceptClaim"> {
    const revision = expectedRevision + 1;
    const acceptedAt = accepted(0);
    this.#claims.push({ id, revision, statement, reason, citations, acceptedAt });
    if (this.#claim(id).state !== "current") {
      this.#claims.pop();
      return refuse(
        "revision_conflict",
        "knowledge base: document revision changed",
        METHODS.acceptClaim,
      );
    }
    return { id, revision, acceptedAt };
  }

  #acceptWork({ expectedRevision, project: _, ...accepted }: Input<"acceptWork">) {
    const known = this.#works.findIndex(({ id }) => id === accepted.id);
    const work = { ...accepted, revision: expectedRevision + 1 };
    if (!this.#documents.has(work.artifact.id)) {
      this.#documents.set(work.artifact.id, {
        title: "Quarterly report, Q3 2026.docx",
        head: work.artifact.revision,
      });
    }
    if (known < 0) {
      this.#works.unshift(work);
    } else {
      this.#works[known] = work;
    }
    return {
      id: work.id,
      revision: work.revision,
      methodVersion: "0".repeat(64),
    } satisfies Output<"acceptWork">;
  }
}
