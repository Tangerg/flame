import type {
  Checkout,
  Content,
  CreateTaskRequest,
  Handoff,
  HandoffFile,
  ForkCheckout,
  HandoffRequest,
  HistoryPreview,
  HistoryProposal,
  ListSessionsRequest,
  ListTasksRequest,
  Page,
  SessionCard,
  TaskKey,
  TaskTree,
  TreeCatalog,
  Workspace,
} from "@flame/runtime-client/wire";
import { VISUAL_NOW, VISUAL_WORKSPACE_ID, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { reviewDiff } from "./diffSnapshot";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

const TASK_ROOT = "/Users/visual/Library/Application Support/Flame/task-worktrees";
const BASE = "1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d";
const PAYMENTS_ID = "visual_payments";
const PAYMENTS_BASE = "9f8e7d6c5b4a39281706f5e4d3c2b1a09f8e7d6c";

const minutesAgo = (minutes: number) => new Date(VISUAL_NOW - minutes * 60_000).toISOString();

function repository(id: string, name: string, hostPath: string): Workspace {
  return {
    id,
    version: "visual_1",
    name,
    root: { id, label: name, hostPath },
    kind: "local",
    state: "ready",
    repositoryId: id,
    sessionCount: 3,
    lastActiveAt: minutesAgo(4),
    isolationAvailable: true,
  };
}

interface RecordedTree {
  id: string;
  title?: string;
  sourceId?: string;
  state?: TaskTree["state"];
  available?: boolean;
  setup?: TaskTree["setup"];
  // Minutes before the recorded moment that the tree last changed hands or saw work.
  changed: number;
  files?: HandoffFile[];
}

const setupOutput = (lines: readonly string[]) => [
  { kind: "text" as const, text: lines.join("\n") },
];

function reviewFiles(path?: string): HandoffFile[] {
  return reviewDiff({ path }).files.map(({ change, text }) => ({
    path: change.path,
    kind: change.kind,
    addedLines: change.addedLines!,
    deletedLines: change.deletedLines!,
    fragments: [text!],
  }));
}

const OTHER_CHANGES: HandoffFile[] = [
  {
    path: "docs/retry-budget.md",
    kind: "added",
    addedLines: 3,
    deletedLines: 0,
    fragments: [
      `diff --git a/docs/retry-budget.md b/docs/retry-budget.md
new file mode 100644
--- /dev/null
+++ b/docs/retry-budget.md
@@ -0,0 +1,3 @@
+# Retry budget
+
+Each upstream host has its own budget.
`,
    ],
  },
  {
    path: "docs/notes/budgets.md",
    oldPath: "docs/notes/retries.md",
    kind: "renamed",
    addedLines: 0,
    deletedLines: 0,
    fragments: [
      `diff --git a/docs/notes/retries.md b/docs/notes/budgets.md
similarity index 100%
rename from docs/notes/retries.md
rename to docs/notes/budgets.md
`,
    ],
  },
  {
    path: "assets/budget.png",
    kind: "added",
    addedLines: 0,
    deletedLines: 0,
    fragments: [
      `diff --git a/assets/budget.png b/assets/budget.png
new file mode 100644
GIT binary patch
literal 12
TcmZQzOe#%DPc2c%&r1aW6{!Q?

literal 0
HcmV?d00001

`,
    ],
  },
];

const patchBytes = (files: HandoffFile[]) =>
  new TextEncoder().encode(files.flatMap((file) => file.fragments).join(""));

const RECORDED: readonly RecordedTree[] = [
  {
    id: "c41f09b27ad84e53b6f0d9127c3ae815",
    title: "Cap the retry budget per upstream host",
    changed: 6,
    files: [...reviewFiles(), ...OTHER_CHANGES],
    setup: {
      command: "npm ci --no-audit --no-fund",
      exitCode: 0,
      output: setupOutput(["added 1184 packages in 21s", ""]),
    },
  },
  {
    id: "07d3c6a8e14b4f2fa9d50b83e6217cfa",
    title: "Move the export format behind the report provider",
    changed: 96,
    files: reviewFiles("sdk/go/protocol/session.go"),
    setup: {
      command: "make generate && npm ci",
      exitCode: 1,
      output: setupOutput([
        "generate protocol",
        "npm error code ERESOLVE",
        "npm error ERESOLVE could not resolve",
        "npm error While resolving: @flame/web@0.0.0",
        "npm error Found: react@19.2.0",
        'npm error Could not resolve dependency: peer react@"^18.0.0" from recorded-chart@2.4.1',
        "make: *** [generate] Error 1",
      ]),
    },
  },
  { id: "5be2910cd7f64a0b8c3e4d17f2a9b680", changed: 31, files: [] },
  { id: "f0a94c1d62e84b7795bd3c08a1e7d246", changed: 1, state: "preparing", available: false },
  {
    id: "3d8b17e5f9c04a62be71d4a0c5968f3e",
    title: "Reconcile card settlements with the ledger",
    sourceId: PAYMENTS_ID,
    changed: 1500,
  },
  {
    id: "a62c0f7e8d1b45939ce4b7205fd8a31c",
    sourceId: PAYMENTS_ID,
    changed: 2900,
    state: "releasing",
    available: false,
  },
  {
    id: "e9715bd3c0a24f868d12a7f5b3046ec9",
    sourceId: PAYMENTS_ID,
    changed: 5800,
    available: false,
  },
];

interface VisualTree {
  task: TaskTree;
  location?: Workspace;
  sessions: SessionCard[];
  // The changes a review shows; absent where the source has moved on.
  files?: HandoffFile[];
}

const taskPath = (id: string) => TASK_ROOT + "/" + id;
export const taskWorkspaceId = (id: string) => "visual_task_" + id.slice(0, 8);

function visualTree(record: RecordedTree): VisualTree {
  const { id, title, sourceId = VISUAL_WORKSPACE_ID, state = "ready", available = true } = record;
  const workspaceId = taskWorkspaceId(id);
  const at = minutesAgo(record.changed);
  return {
    task: {
      id,
      version: `${id}-1`,
      sourceId,
      workspaceId,
      baseCommit: sourceId === PAYMENTS_ID ? PAYMENTS_BASE : BASE,
      state,
      available,
      setup: record.setup,
      updatedAt: at,
    },
    ...(available && {
      location: {
        id: workspaceId,
        version: "visual_1",
        name: id,
        root: { id: workspaceId, label: id, hostPath: taskPath(id) },
        kind: "task",
        state: "ready",
        repositoryId: sourceId,
        sessionCount: title ? 1 : 0,
        ...(title && { lastActiveAt: at }),
        isolationAvailable: true,
      },
    }),
    sessions: title ? [recordedSession(id.slice(0, 8), workspaceId, title, at)] : [],
    files: record.files,
  };
}

function recordedSession(id: string, workspaceId: string, title: string, at: string): SessionCard {
  return {
    session: {
      id: `session-${id}`,
      historyId: `history-${id}`,
      version: "visual_1",
      title,
      workspaceId,
      createdAt: at,
      lastActivityAt: at,
      updatedAt: at,
      isolated: true,
    },
    activity: "idle",
    defaults: { version: "visual-defaults" },
    preferences: { version: "visual-preferences", favorite: false },
    openRequests: 0,
    hasFailedChild: false,
  };
}

const PATCH_REF = "visual-fork-";

/** The recorded Runtime's worktrees, with the refusals its own rules give. */
export function visualCheckout(workspaceId: string): Checkout {
  return {
    workspaceId,
    repositoryId: workspaceId,
    revision: `${workspaceId}-1`,
    head: workspaceId === PAYMENTS_ID ? PAYMENTS_BASE : BASE,
    branch: "main",
    detached: false,
    dirty: false,
    linked: false,
    observedAt: new Date().toISOString(),
  };
}

export type VisualWorktreeState = "ready" | "lost" | "changed" | "sessions" | "picker";

export class VisualWorktrees {
  readonly #sources = new Map(
    [
      repository(VISUAL_WORKSPACE_ID, "scope", VISUAL_WORKSPACE_PATH),
      repository(PAYMENTS_ID, "payments", "/Users/visual/payments"),
    ].map((source) => [source.id, source]),
  );
  #trees = RECORDED.map(visualTree);
  readonly #staged = new Set<string>();
  #unread?: string;
  #removed?: string;
  #started?: string;

  constructor(
    private readonly changed: () => void,
    private state: VisualWorktreeState,
  ) {
    if (state === "sessions") {
      this.matchTitles("Compare carrier quotes");
      const empty = visualTree({ id: "5be2910cd7f64a0b8c3e4d17f2a9b680", changed: 31, files: [] });
      this.#trees.push(empty);
      this.#unread = this.#trees[0]?.location?.id;
      this.#removed = this.#trees[1]?.sessions[0]?.session.id;
      this.#started = empty.location?.id;
    }
    if (state === "picker") {
      const tree = visualTree({
        id: "c41f09b27ad84e53b6f0d9127c3ae815",
        title: "Compare carrier quotes",
        changed: 2,
        files: reviewFiles(),
      });
      const location = tree.location!;
      const pinned = recordedSession(
        "pinned",
        location.id,
        "Check carrier invoices",
        minutesAgo(1500),
      );
      pinned.preferences.favorite = true;
      const removed = recordedSession("removed", location.id, "Reconcile returns", minutesAgo(14));
      this.#removed = removed.session.id;
      tree.sessions.unshift(pinned);
      tree.sessions.push(
        removed,
        recordedSession("invoice", location.id, "Check carrier invoices", minutesAgo(25)),
        ...Array.from({ length: 19 }, (_, i) =>
          recordedSession(
            `rate-${i}`,
            location.id,
            `Shipping rates for zone ${i + 1}`,
            minutesAgo(35 + i * 12),
          ),
        ),
        recordedSession("freight", location.id, "West Coast freight notes", minutesAgo(440)),
      );
      location.sessionCount = tree.sessions.length;
      this.#trees = [tree];
    }
  }

  workspace(id: string): Workspace | undefined {
    return (
      this.#sources.get(id) ?? this.#trees.find(({ location }) => location?.id === id)?.location
    );
  }

  matchTitles(title: string) {
    this.#trees = [
      visualTree({
        id: "c41f09b27ad84e53b6f0d9127c3ae815",
        title,
        changed: 2,
        files: reviewFiles(),
      }),
      visualTree({ id: "c41f09b8e14b4f2fa9d50b83e6217cfa", title, changed: 3, files: [] }),
    ];
  }

  move() {
    for (const { location } of this.#trees) {
      if (location?.root.hostPath) location.root.hostPath = location.root.hostPath + "-moved";
    }
  }

  sessions({
    workspaceId,
    idPrefix,
    favorite,
    search,
    cursor,
    limit,
  }: ListSessionsRequest): Page<SessionCard> {
    const tree = this.#trees.find(({ location }) => location?.id === workspaceId);
    if (!workspaceId || !tree?.location) return { items: [] };
    if (this.#unread === workspaceId) {
      this.#unread = undefined;
      throw new VisualRefusal("unavailable", "The session title is unavailable.");
    }
    if (cursor && this.state === "picker") {
      this.state = "ready";
      throw new VisualRefusal("unavailable", "The next page is unavailable.");
    }
    if (idPrefix && this.#removed === idPrefix) {
      this.#removed = undefined;
      tree.sessions = tree.sessions.filter(({ session }) => session.id !== idPrefix);
      tree.location.sessionCount = tree.sessions.length;
    }
    if (this.#started === workspaceId) {
      this.#started = undefined;
      this.startSession(workspaceId, "Review changes from another window");
    }
    const cards = tree.sessions.filter(
      ({ session, preferences }) =>
        (!idPrefix || session.id.startsWith(idPrefix)) &&
        (favorite === undefined || preferences.favorite === favorite) &&
        (!search || session.title.toLowerCase().includes(search.toLowerCase())),
    );
    const start = Number(cursor ?? 0);
    const end = start + (limit ?? cards.length);
    return { items: cards.slice(start, end), next: end < cards.length ? String(end) : undefined };
  }

  startSession(workspaceId: string | undefined, title: string): SessionCard {
    const tree = this.#trees.find(({ location }) => location?.id === workspaceId);
    if (!tree?.location || tree.sessions.length) {
      throw new Error("Expected an empty recorded worktree");
    }
    const card = recordedSession(crypto.randomUUID(), tree.location.id, title, minutesAgo(0));
    tree.sessions.push(card);
    tree.location.sessionCount = 1;
    tree.location.lastActiveAt = card.session.lastActivityAt;
    return card;
  }

  previewFork(proposal: HistoryProposal, retained: number): HistoryPreview {
    const id = crypto.randomUUID();
    const review: HistoryPreview = {
      proposal,
      preview: { id, condition: "visual", expiresAt: new Date(Date.now() + 600_000).toISOString() },
      affectedRoots: [],
      attachments: 0,
      removed: 0,
      retained,
    };
    if (proposal.newTask) {
      const tree = this.#trees.find(({ files }) => files?.length);
      if (!tree?.files) throw new VisualRefusal("workspace_changed", "No recorded checkout");
      review.worktree = {
        source: visualCheckout(tree.task.sourceId),
        plannedRoot: { id, label: id, hostPath: taskPath(id) },
        patch: {
          ref: PATCH_REF + tree.task.id,
          bytes: String(patchBytes(tree.files).length),
          mediaType: "text/x-diff",
          purpose: "result",
          name: "worktree.patch",
          sha256: "0".repeat(64),
        },
      };
    }
    return review;
  }

  registerFork({ source, plannedRoot, patch }: ForkCheckout, session: SessionCard) {
    const tree = visualTree({
      id: plannedRoot.id,
      sourceId: source.workspaceId,
      changed: 0,
      title: session.session.title,
      files: this.#files(patch.ref),
    });
    this.#trees.push({ ...tree, sessions: [session] });
  }

  list({ sourceId, workspaceId, taskId }: ListTasksRequest): TreeCatalog {
    return {
      items: this.#trees
        .map(({ task }) => task)
        .filter(
          (task) =>
            (!sourceId || task.sourceId === sourceId) &&
            (!workspaceId || task.workspaceId === workspaceId) &&
            (!taskId || task.id === taskId),
        ),
      sources: [...this.#sources.values()].filter(
        ({ id }) => id === sourceId || this.#trees.some(({ task }) => task.sourceId === id),
      ),
    };
  }

  preview(key: TaskKey): Handoff {
    const { task, files } = this.#ready(key);
    if (!files || this.#staged.has(task.sourceId)) {
      throw new VisualRefusal("workspace_changed", "The workspace changed");
    }
    return {
      preview: {
        id: task.version,
        condition: task.version,
        expiresAt: new Date(Date.now() + 600_000).toISOString(),
      },
      task,
      target: { head: task.baseCommit, branch: "main" },
      digest: task.version.padEnd(64, "0"),
      files,
    };
  }

  patch({ ref }: Content): Uint8Array<ArrayBuffer> | undefined {
    if (ref.startsWith(PATCH_REF)) return patchBytes(this.#files(ref));
  }

  #files(ref: string) {
    const tree = this.#trees.find(({ task }) => PATCH_REF + task.id === ref);
    if (!tree?.files) throw new Error("No recorded files for " + ref);
    return tree.files;
  }

  handoff({ preview }: HandoffRequest): TaskTree {
    const tree = this.#trees.find(({ task }) => task.version === preview.id);
    if (!tree) throw new VisualRefusal("preview_expired", "The preview expired", true);
    this.#staged.add(tree.task.sourceId);
    tree.task = { ...tree.task, version: `${tree.task.version}-staged` };
    return this.#completed(tree.task);
  }

  release(key: TaskKey): TaskTree {
    if (this.state === "changed") {
      const tree = this.#ready(key);
      this.state = "ready";
      tree.task = { ...tree.task, version: `${tree.task.version}-changed` };
      this.changed();
    }
    const tree = this.#ready(key);
    if (tree.sessions.length || tree.files?.length) {
      throw new VisualRefusal("task_in_use", "The task is in use", true);
    }
    this.#trees = this.#trees.filter((candidate) => candidate !== tree);
    return this.#completed({ ...tree.task, state: "released", available: false });
  }

  async create({ sourceId, base, setup }: CreateTaskRequest): Promise<TaskTree> {
    // A setup command holds the reply until it ends, as it does in a Runtime.
    if (setup) await new Promise((resolve) => setTimeout(resolve, 3000));
    if (base !== "HEAD" && base !== "main") {
      throw new VisualRefusal("invalid_params", "a valid commit or branch is required", true);
    }
    const tree = visualTree({
      id: crypto.randomUUID().replaceAll("-", ""),
      sourceId,
      changed: 0,
      files: [],
      setup: setup ? { command: setup, exitCode: 0 } : undefined,
    });
    this.#trees.push(tree);
    return this.#completed(tree.task);
  }

  #completed(task: TaskTree): TaskTree {
    this.changed();
    return this.reply(task);
  }

  reply<T>(value: T): T {
    if (this.state === "lost") {
      this.state = "ready";
      throw new VisualLostReply(value);
    }
    return value;
  }

  #ready({ taskId, version }: TaskKey): VisualTree {
    const tree = this.#trees.find(({ task }) => task.id === taskId);
    if (!tree) throw new VisualRefusal("not_found", "The task worktree is not registered", true);
    if (tree.task.version !== version) {
      throw new VisualRefusal("version_conflict", "The task version changed", true);
    }
    if (tree.task.state !== "ready") {
      throw new VisualRefusal("task_not_ready", "The task is not ready", true);
    }
    return tree;
  }
}
