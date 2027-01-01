import type { CallPluginRequest } from "@flame/runtime-client/wire";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "../../../../plugins/memory/component/methods";
import { VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { VISUAL_MEMORY_BINDING } from "./componentSnapshots";
import { VisualLostReply, visualPluginRefusal } from "./visualRefusal";

type Item = MethodOutputs[typeof METHODS.list]["rows"][number];
const USER = "";

function target({
  scope,
  project,
  cwd,
}: MethodInputs[typeof METHODS.add] | MethodInputs[typeof METHODS.list]) {
  return scope === "user" ? USER : (project ?? cwd);
}

// What the first command meets: a change made elsewhere, or a connection that
// closes before the answer. A full archive takes nothing more.
const VISUAL_MEMORY_STATES = ["conflict", "removed", "lost", "checking", "full"] as const;
export type VisualMemoryState = (typeof VISUAL_MEMORY_STATES)[number];

export const isVisualMemoryState = (value: string | null): value is VisualMemoryState =>
  VISUAL_MEMORY_STATES.includes(value as VisualMemoryState);

const CAPACITY = 512;
const PAGE = 100;
const MAX_CONTENT = 4096;

const refuse = visualPluginRefusal(VISUAL_MEMORY_BINDING);

const item = (
  project: string,
  number: number,
  updatedAt: string,
  content: string | readonly string[],
  change: Partial<Item> = {},
): Item => ({
  id: `mem_${number.toString(16).padStart(32, "0")}`,
  revision: 1,
  scope: project === USER ? "user" : "project",
  project,
  content: typeof content === "string" ? content : content.join("\n"),
  origin: project === USER ? "user" : "auto",
  status: "active",
  pinned: false,
  createdAt: updatedAt,
  updatedAt,
  ...change,
});

const RECORDED: readonly Item[] = [
  item(
    VISUAL_WORKSPACE_PATH,
    2,
    "2026-07-30T16:20:00Z",
    "Prefers the diff read worst-risk-first.",
    {
      status: "pending",
    },
  ),
  item(
    VISUAL_WORKSPACE_PATH,
    1,
    "2026-07-31T10:00:00Z",
    "The compaction cutpoint is chosen by the Runtime, never by the client.",
    { pinned: true },
  ),
  item(
    USER,
    3,
    "2026-07-31T10:00:00Z",
    "Prefers concise summaries with source paths and concrete next steps.",
  ),
];

const LONG: readonly Item[] = [
  ...RECORDED,
  item(
    VISUAL_WORKSPACE_PATH,
    0x10,
    "2026-07-31T09:12:00Z",
    [
      "Review findings are reported by risk, then grouped by file.",
      "",
      "Each finding cites the changed line range and the exact command output that supports it; a summary never replaces the recorded evidence.",
    ],
    { status: "pending" },
  ),
  item(
    VISUAL_WORKSPACE_PATH,
    0x11,
    "2026-07-30T08:05:00Z",
    [
      "工作区的格式检查统一使用仓库根目录的配置，不要在子包内另行添加格式化规则。",
      "",
      "",
      "检查失败时先保留原始输出，再说明受影响的文件和行号；不要只给出“已修复”之类的结论。",
    ],
    { pinned: true },
  ),
  item(
    VISUAL_WORKSPACE_PATH,
    0x12,
    "2026-07-31T11:48:00Z",
    [
      "The failing fixture output from the last compaction review is retained at:",
      "",
      `${VISUAL_WORKSPACE_PATH}/.flame/evidence/${"recorded-compaction-boundary-".repeat(6)}trajectory.jsonl`,
      "",
      "Re-read that file before proposing a fix.",
    ],
    { status: "pending" },
  ),
  item(
    VISUAL_WORKSPACE_PATH,
    0x13,
    "2026-07-30T17:25:00Z",
    [
      "Release notes for this workspace are written in English and Chinese.",
      "",
      "Keep both versions in the same entry so reviewers can compare the wording line by line. 中英文版本放在同一条目中，便于逐行对照。",
    ],
    { pinned: true, origin: "user" },
  ),
  item(
    VISUAL_WORKSPACE_PATH,
    0x16,
    "2026-07-31T09:40:00Z",
    "Diff review reads the worktree comparison first and the branch comparison only when the user asks for it. Renamed files are reviewed under their new path, with the previous path kept beside the heading so earlier comments still resolve. Generated resources, lockfiles and snapshots are listed but not reviewed line by line unless their change is unexpected for the task; when that happens the review states which source change should have produced them and whether it is present in the same diff.",
  ),
  item(
    USER,
    0x20,
    "2026-07-30T11:15:00Z",
    [
      "Answer in the language of the question.",
      "",
      "When a question mixes English and Chinese, reply in Chinese and keep code identifiers, paths and commands in their original form.",
    ],
    { pinned: true },
  ),
  item(USER, 0x21, "2026-07-29T08:30:00Z", [
    "回答时先给结论，再列出依据。",
    "",
    "涉及文件时写出完整路径；涉及命令时给出可以直接复制的形式，并说明预期输出。",
  ]),
  item(
    USER,
    0x23,
    "2026-07-31T08:20:00Z",
    "Never report a task as finished while a check is failing or was skipped. State which checks ran, which were not run and why, and paste the relevant failing output verbatim instead of paraphrasing it. If a failure predates the change, say so and show how that was established, for example by running the same check on the unchanged revision.",
    { pinned: true },
  ),
  item(USER, 0x24, "2026-07-30T15:00:00Z", [
    "提交说明使用英文，第一行不超过七十二个字符。",
    "",
    "",
    "正文说明改动原因而不是复述差异；如果改动涉及界面，附上前后对比的截图路径。",
  ]),
];

const full = (): Item[] =>
  Array.from({ length: CAPACITY }, (_, index) =>
    item(
      VISUAL_WORKSPACE_PATH,
      0x1000 + index,
      new Date(Date.parse("2026-07-31T10:00:00Z") - index * 3_600_000).toISOString(),
      `${LONG[index % LONG.length]!.content.split("\n")[0]} (${index + 1})`,
      { status: index % 40 === 0 ? "pending" : "active" },
    ),
  );

// The backend's order: pending first, then pinned, then the latest change.
const inOrder = (left: Item, right: Item) =>
  right.status.localeCompare(left.status) ||
  Number(right.pinned) - Number(left.pinned) ||
  right.updatedAt.localeCompare(left.updatedAt);

export class VisualMemory {
  #items: Item[];
  #mishap: Exclude<VisualMemoryState, "full"> | undefined;

  constructor(
    { long = false, state }: { long?: boolean; state?: VisualMemoryState },
    private readonly changed: () => void,
  ) {
    this.#items = state === "full" ? full() : structuredClone([...(long ? LONG : RECORDED)]);
    this.#mishap = state === "full" ? undefined : state;
  }

  call({ operation, input }: CallPluginRequest): unknown {
    if (operation === METHODS.list) return this.#page(input as MethodInputs[typeof METHODS.list]);
    const mishap = this.#mishap;
    this.#mishap = undefined;
    if (mishap === "conflict") {
      const { id } = input as { id?: string };
      const other = this.#items.find((candidate) => candidate.id === id);
      if (other) this.#replace(other, { content: `${other.content}\n\nChanged elsewhere.` });
    }
    if (mishap === "removed" && operation !== METHODS.add) this.#change(METHODS.delete, input);
    try {
      const output = this.#change(operation, input);
      if (mishap === "lost") throw new VisualLostReply({ output });
      if (mishap === "checking") throw VisualLostReply.checking({ output });
      return output;
    } finally {
      this.changed();
    }
  }

  #page(input: MethodInputs[typeof METHODS.list]): MethodOutputs[typeof METHODS.list] {
    const project = target(input);
    const items = this.#items.filter((candidate) => candidate.project === project).sort(inOrder);
    const from = Number(input.cursor || 0);
    const next = from + PAGE;
    return {
      rows: structuredClone(items.slice(from, next)),
      nextCursor: next < items.length ? String(next) : "",
      capacity: CAPACITY,
    };
  }

  #change(operation: string, input: unknown): unknown {
    switch (operation) {
      case METHODS.add: {
        const request = input as MethodInputs[typeof METHODS.add];
        const { content } = request;
        this.#admit(content, operation);
        const project = target(request);
        const items = this.#items.filter((candidate) => candidate.project === project);
        const kept = items.find((candidate) => candidate.content === content);
        if (kept?.status === "active") return { item: structuredClone(kept), changed: false };
        if (kept) {
          return {
            item: this.#replace(kept, { status: "active", origin: "user", pinned: false }),
            changed: true,
          };
        }
        if (items.length >= CAPACITY) {
          refuse("target_full", "agentmemory: target is full", operation);
        }
        const added = item(project, Date.now(), new Date().toISOString(), content, {
          origin: "user",
        });
        this.#items.push(added);
        return { item: structuredClone(added), changed: true };
      }
      case METHODS.update: {
        const { id, expectedRevision, content, pinned } =
          input as MethodInputs[typeof METHODS.update];
        const current = this.#item(id, expectedRevision, operation);
        if (content !== undefined) this.#admit(content, operation);
        if (
          this.#items.some(
            (other) =>
              other !== current && other.project === current.project && other.content === content,
          )
        ) {
          refuse(
            "duplicate_content",
            "agentmemory: content already belongs to another item in this target",
            operation,
          );
        }
        return this.#replace(current, {
          pinned: pinned ?? current.pinned,
          ...(content !== undefined && {
            content,
            origin: "user",
            status: "active",
          }),
        });
      }
      case METHODS.review: {
        const { id, expectedRevision, decision } = input as MethodInputs[typeof METHODS.review];
        const current = this.#item(id, expectedRevision, operation);
        if (current.status !== "pending") {
          refuse("not_pending", "agentmemory: item is not pending review", operation);
        }
        if (decision === "approve") {
          this.#replace(current, { status: "active" });
        } else {
          this.#items = this.#items.filter((other) => other !== current);
        }
        return {};
      }
      case METHODS.delete: {
        const { id, expectedRevision } = input as MethodInputs[typeof METHODS.delete];
        const current = this.#item(id, expectedRevision, operation);
        this.#items = this.#items.filter((other) => other !== current);
        return {};
      }
      default:
        throw new Error(`Visual memory has no response for "${operation}"`);
    }
  }

  #admit(content: string, operation: string) {
    if ([...content].length > MAX_CONTENT) {
      refuse(
        "invalid_input",
        "memory: invalid input: item content exceeds 4096 Unicode characters",
        operation,
      );
    }
  }

  #item(id: string, expectedRevision: Item["revision"], operation: string): Item {
    const found = this.#items.find((candidate) => candidate.id === id);
    if (!found) return refuse("not_found", "agentmemory: item not found", operation);
    if (Number(expectedRevision) !== Number(found.revision)) {
      return refuse("revision_conflict", "agentmemory: item revision changed", operation);
    }
    return found;
  }

  #replace(current: Item, change: Partial<Item>): Item {
    const next = {
      ...current,
      ...change,
      revision: Number(current.revision) + 1,
      updatedAt: new Date().toISOString(),
    };
    this.#items = this.#items.map((other) => (other === current ? next : other));
    return structuredClone(next);
  }
}
