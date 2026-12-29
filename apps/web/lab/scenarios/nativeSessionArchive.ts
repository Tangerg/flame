import type { CallPluginRequest } from "@flame/runtime-client/wire";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../plugins/acp/package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "../../../../plugins/acp/component/methods";
import {
  VISUAL_NOW,
  VISUAL_WORKSPACE,
  VISUAL_BILLING_FOLDER,
  visualFolder,
} from "./agentFixtureFacts";
import { VISUAL_NATIVE_SESSIONS_BINDING } from "./componentSnapshots";
import { VisualLostReply, VisualRefusal, visualPluginRefusal } from "./visualRefusal";

type Session = MethodOutputs[typeof METHODS.get];
type Event = Session["events"][number];
type Said = Omit<Event, "place">;
type Tool = NonNullable<Event["tool"]>;
type Question = Session["permissions"][number];

const VISUAL_NATIVE_SESSION_STATES = [
  "empty",
  // Two agents are set up.
  "agents",
  "agents-unread",
  // What the first command meets.
  "unavailable",
  "signedOut",
  "folderless",
  "lost",
  "checking",
  "expired",
  // The agent keeps its sessions to itself.
  "unlisted",
  // The first request is about several files at once.
  "files",
] as const;
export type VisualNativeSessionState = (typeof VISUAL_NATIVE_SESSION_STATES)[number];

export const isVisualNativeSessionState = (
  value: string | null,
): value is VisualNativeSessionState =>
  VISUAL_NATIVE_SESSION_STATES.includes(value as VisualNativeSessionState);

const MINUTE = 60_000;
const FILE = `${VISUAL_WORKSPACE.path}/apps/web/src/features/shell/panel/DockResizer.tsx`;
const refuse = visualPluginRefusal(VISUAL_NATIVE_SESSIONS_BINDING);
const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

const tool = (id: string, more: Omit<Tool, "id">): Said => ({
  kind: "tool",
  tool: { id, status: "completed", ...more },
});
const user = (text: string): Said => ({ kind: "user", text });
const agent = (text: string): Said => ({ kind: "agent", text });
const thought = (text: string): Said => ({ kind: "thought", text });

const OPTIONS: Question["options"] = [
  { id: "once", name: "Allow once", kind: "allow_once" },
  { id: "always", name: "Always allow", kind: "allow_always" },
  { id: "reject", name: "Reject", kind: "reject_once" },
];

const BEFORE = `export function DockResizer({ row }: { row: HTMLElement }) {
  const rail = useRef<HTMLDivElement>(null);
  const width = clampDockWidth(persistedWidth, row.clientWidth);

  function start(event: PointerEvent) {
    const origin = event.clientX;
    let dragging = true;
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", finish);
  }

  return <div ref={rail} role="separator" onPointerDown={start} />;
}
`;
const AFTER = BEFORE.replace(
  "const width = clampDockWidth(persistedWidth, row.clientWidth);",
  "const width = readDockWidth(row);",
).replace(
  `    let dragging = true;
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", finish);
`,
  `    rail.current?.setPointerCapture(event.pointerId);
    preview(clampDockWidth(width + event.clientX - origin, row.clientWidth));
`,
);

const EDIT: Question = {
  id: "ask-edit",
  toolId: "edit",
  input: JSON.stringify({ filePath: FILE, oldString: "…", newString: "…" }),
  changes: [{ path: FILE, before: BEFORE, after: AFTER }],
  options: OPTIONS,
};
const EDIT_ALL: Question = {
  ...EDIT,
  truncated: true,
  changes: [
    { path: FILE, before: BEFORE, after: AFTER },
    {
      path: FILE.replace("DockResizer.tsx", "readDockWidth.ts"),
      after: `/** The width on screen, which the saved one may lag behind. */
export function readDockWidth(row: HTMLElement): number {
  const dock = row.querySelector<HTMLElement>("[data-dock]");
  return dock?.getBoundingClientRect().width ?? 0;
}
`,
    },
    {
      path: `${VISUAL_WORKSPACE.path}/apps/web/src/styles/dock.css`,
      before: `.dock-rail { touch-action: auto; }\n`,
      after: `.dock-rail { touch-action: none; }\n`,
    },
  ],
};
const RUN: Question = {
  id: "ask-run",
  toolId: "run",
  input: JSON.stringify({
    command: "npm run check --workspace @flame/web -- --reporter=dot && git status --short",
    description: "Check the web package and list what changed",
  }),
  options: OPTIONS,
};

const LONG_REQUEST = `The dock jumps when I drag its edge quickly. Please find out why and fix it.

What I see:
- the width follows the pointer for a moment
- then it snaps back to the saved width
- the longer the drag, the bigger the jump

It should follow the pointer the whole time and keep the width where I let go. The keyboard has to
work as well: arrow keys move the edge in steps, Home and End go to the limits.

Please keep the change small, and leave the layout of the workbench as it is.`;

const REPLY = `The width was read from the store on every render, so a render during the drag put the saved value back.

I changed three things in \`DockResizer.tsx\`:

- the drag starts from the width that is **on screen**, not from the saved one
- the pointer is captured, so a fast drag no longer loses the edge
- the new width is saved once, when you let go

| Input | Before | Now |
| --- | --- | --- |
| Pointer | jumped back | follows |
| Arrow keys | ignored | 16 px steps |

\`\`\`ts
const width = readDockWidth(row);
\`\`\`

The checks of the web package pass. I did not touch the layout of the workbench.`;

interface Kept {
  readonly session: Omit<Session, "events" | "permissions" | "waiting">;
  events: Said[];
  questions: Question[];
  /** The first place that is still kept. */
  readonly start: number;
}

const sessionId = (index: number) => index.toString(16).padStart(2, "0").repeat(32);

function kept(
  index: number,
  title: string | undefined,
  minutesAgo: number,
  events: Said[],
  more: Partial<Omit<Session, "workspaceId" | "cwd">> & {
    questions?: Question[];
    start?: number;
    folder?: typeof VISUAL_WORKSPACE;
  } = {},
): Kept {
  const { questions = [], start = 1, folder = VISUAL_WORKSPACE, ...session } = more;
  return {
    session: {
      id: sessionId(index),
      nativeId: `ses_${String(index).padStart(4, "0")}c1d7e8`,
      cwd: folder.path,
      workspaceId: folder.id,
      machine: "visual",
      agent: "OpenCode 2.6.7",
      agentId: "opencode",
      title,
      updatedAt: new Date(VISUAL_NOW - minutesAgo * MINUTE).toISOString(),
      connected: false,
      turn: {
        id: `turn-${String(index)}`,
        status: "finished",
        stopReason: "end_turn",
        cancelRequested: false,
      },
      ...session,
    },
    events,
    questions,
    start,
  };
}

const running = (index: number) => ({
  id: `turn-${String(index)}`,
  status: "running" as const,
  cancelRequested: false,
});

const FIXED: Said[] = [
  user(LONG_REQUEST),
  thought(
    "**Reading the component first**\n\nThe width comes from the store. If a render happens during the drag, the saved value wins. Let me look at who renders.",
  ),
  tool("find", { kind: "search", title: "DockResizer|clampDockWidth" }),
  tool("read-1", { kind: "read", title: "read", path: FILE }),
  tool("read-2", {
    kind: "read",
    title: "read",
    path: `${VISUAL_WORKSPACE.path}/apps/web/src/features/shell/panel/dockWidth.ts`,
    others: 2,
  }),
  agent(
    "The saved width is read on every render. I will let the drag own the width until it ends.",
  ),
  tool("edit-1", { kind: "edit", title: FILE, path: FILE, answer: "allow_once" }),
  tool("run-1", {
    kind: "execute",
    title: "npm run check --workspace @flame/web -- --reporter=dot",
    answer: "allow_always",
  }),
  tool("run-2", {
    kind: "execute",
    title: "rm -rf node_modules/.cache",
    status: "failed",
    answer: "reject_once",
  }),
  agent(REPLY),
];

const archive = (): Kept[] => [
  kept(
    1,
    "Move the edge of the dock with the pointer",
    3,
    FIXED.slice(0, 6).concat(
      tool("edit", { kind: "edit", title: FILE, path: FILE, status: "pending" }),
      tool("run", { kind: "execute", title: "shell", status: "pending" }),
    ),
    { connected: true, turn: running(1), questions: [EDIT, RUN] },
  ),
  kept(2, "Fix the dock that jumps during a quick drag", 26, FIXED, { connected: true }),
  kept(
    3,
    "Explain how the releases are signed",
    58,
    [
      user("How are the releases of this project signed?"),
      tool("read-3", {
        kind: "read",
        title: "read",
        path: `${VISUAL_WORKSPACE.path}/docs/release.md`,
      }),
      {
        kind: "failure",
        text: "The provider returned 529: the model is overloaded. Try again later.",
      },
    ],
    { turn: { ...running(3), status: "failed" } },
  ),
  kept(
    4,
    "Update the dependencies of the desktop app",
    60 * 5,
    [
      user("Update the dependencies of the desktop app and run its tests."),
      tool("run-4", { kind: "execute", title: "npm outdated --workspace @flame/desktop" }),
      tool("run-5", {
        kind: "execute",
        title: "npm install --workspace @flame/desktop electron@latest",
        status: "in_progress",
      }),
      { kind: "disconnected", text: "acp: the peer closed the connection" },
    ],
    { turn: { ...running(4), status: "unconfirmed" } },
  ),
  kept(
    5,
    "Compare the invoices of the last month with what the finance service has booked for each customer",
    60 * 27,
    [
      user("Compare the invoices of the last month with what the finance service has booked."),
      agent(
        "I compared 214 invoices. 209 match. These five differ:\n\n1. **INV-1042**: booked twice\n2. **INV-1057**: the amount is 12.40 € lower",
      ),
    ],
    {
      folder: VISUAL_BILLING_FOLDER,
      turn: { ...running(5), status: "finished", stopReason: "max_tokens" },
    },
  ),
  kept(
    6,
    "Write the notes for release 1.8",
    60 * 30,
    [
      agent("Here is the second draft. It is shorter and starts with what changes for the reader."),
      user("Good. Put the fixes last."),
      { ...agent("Done. The fixes now follow the new features."), truncated: true },
    ],
    {
      start: 41,
      turn: { ...running(6), status: "finished", stopReason: "cancelled", cancelRequested: true },
    },
  ),
  kept(7, undefined, 60 * 52, [], { turn: undefined }),
];

const NATIVE = [
  { id: "ses_0002c1d7e8", title: "Fix the dock that jumps during a quick drag", minutesAgo: 26 },
  { id: "ses_7f20", title: "Find the slow query on the orders page", minutesAgo: 60 * 20 },
  { id: "ses_81aa", title: "Rename the settings of the importer", minutesAgo: 60 * 44 },
  { id: "ses_90c3", minutesAgo: 60 * 97 },
];

const program = (agentId: string) => (agentId === "pi" ? "pi-acp 0.9" : "OpenCode 2.6.7");

function available(agentId: string, workspaceId: string): typeof NATIVE {
  if (workspaceId === VISUAL_BILLING_FOLDER.id) {
    return [{ id: "ses_invoice", title: "Reconcile the September invoices", minutesAgo: 12 }];
  }
  if (workspaceId !== VISUAL_WORKSPACE.id) return [];
  if (agentId === "pi") {
    return [
      { id: "ses_7f20", title: "Sort the warehouse receipts by date", minutesAgo: 42 },
      { id: "ses_44ca", title: "Check the delivery labels", minutesAgo: 60 * 54 },
    ];
  }
  return NATIVE;
}

/** Plays agents that keep their own sessions. */
export class VisualNativeSessions {
  readonly #sessions: Kept[];
  #mishap: VisualNativeSessionState | undefined;
  #turns = 100;
  #answered: (() => void) | undefined;

  constructor(
    private readonly state: VisualNativeSessionState | undefined,
    private readonly changed: () => void,
  ) {
    this.#sessions = state === "empty" ? [] : archive();
    if (state === "files") this.#sessions[0]!.questions[0] = EDIT_ALL;
    this.#mishap = state;
  }

  call({ operation, input }: CallPluginRequest): unknown {
    switch (operation) {
      case METHODS.agents:
        if (this.#mishap === "agents-unread") {
          this.#mishap = undefined;
          throw new VisualRefusal("internal", "The agent list could not be read.");
        }
        return {
          defaultAgentId: "opencode",
          agents: [
            { id: "opencode", name: "OpenCode" },
            ...(this.state === "agents" ||
            this.state === "agents-unread" ||
            this.state === "unlisted"
              ? [{ id: "pi", name: "Pi" }]
              : []),
          ],
        } satisfies MethodOutputs[typeof METHODS.agents];
      case METHODS.registered:
        return {
          sessions: this.#sessions
            .map((kept) => this.#summary(kept))
            .toSorted((left, right) => right.updatedAt.localeCompare(left.updatedAt)),
        } satisfies MethodOutputs[typeof METHODS.registered];
      case METHODS.get:
        return this.#read((input as MethodInputs[typeof METHODS.get]).id);
      case METHODS.list:
        return this.#list(input as MethodInputs[typeof METHODS.list]);
      case METHODS.create:
        return this.#command(operation, () =>
          this.#create(input as MethodInputs[typeof METHODS.create]),
        );
      case METHODS.open:
        return this.#command(operation, () =>
          this.#open(input as MethodInputs[typeof METHODS.open]),
        );
      case METHODS.prompt: {
        const { id, text } = input as MethodInputs[typeof METHODS.prompt];
        return this.#command(operation, () => this.#prompt(this.#find(id, operation), text));
      }
      case METHODS.cancel: {
        const { id } = input as MethodInputs[typeof METHODS.cancel];
        return this.#command(operation, () => this.#cancel(this.#find(id, operation)));
      }
      case METHODS.permission: {
        const answer = input as MethodInputs[typeof METHODS.permission];
        return this.#command(operation, () => this.#answer(answer, operation));
      }
      default:
        throw new Error(`Visual native sessions have no response for "${operation}"`);
    }
  }

  async #command(operation: string, act: () => unknown) {
    const starts = operation === METHODS.create || operation === METHODS.open;
    await wait(starts ? 1500 : 250);
    const mishap = this.#mishap;
    this.#mishap = undefined;
    if (mishap === "unavailable") {
      return refuse("agent_unavailable", "the configured ACP executable is unavailable", operation);
    }
    if (mishap === "signedOut") {
      return refuse("sign_in_required", "Run `opencode auth login` in a terminal.", operation);
    }
    if (mishap === "folderless") {
      return refuse("workspace_unavailable", "the workspace folder does not exist", operation);
    }
    const receipt = act();
    this.changed();
    if (mishap === "lost") throw new VisualLostReply({ output: receipt });
    if (mishap === "expired") {
      throw new VisualLostReply({ output: receipt }, async (key) => ({ key, state: "expired" }));
    }
    if (mishap === "checking") throw VisualLostReply.checking({ output: receipt });
    return receipt;
  }

  #find(id: string, operation: string): Kept {
    const found = this.#sessions.find(({ session }) => session.id === id);
    return (
      found ?? refuse("session_unavailable", "the native session is not registered here", operation)
    );
  }

  #summary({ session, questions }: Kept) {
    return { ...session, waiting: questions.length > 0 };
  }

  #read(id: string): Session {
    const kept = this.#find(id, METHODS.get);
    return structuredClone({
      ...this.#summary(kept),
      ...(kept.session.connected && { capabilities: this.#capabilities() }),
      permissions: kept.questions,
      events: kept.events.map((event, index) => ({ place: kept.start + index, ...event })),
    });
  }

  #capabilities() {
    return { list: this.state !== "unlisted", load: true, resume: true };
  }

  async #list({ agentId = "opencode", locator, cursor }: MethodInputs[typeof METHODS.list]) {
    await wait(900);
    if (this.#mishap === "unavailable") {
      return refuse(
        "agent_unavailable",
        "the configured ACP executable is unavailable",
        METHODS.list,
      );
    }
    const folder = visualFolder(locator);
    if (!folder) {
      return refuse("workspace_unavailable", "the workspace folder does not exist", METHODS.list);
    }
    const rows = this.state === "unlisted" ? [] : available(agentId, folder.id);
    const size = agentId === "pi" ? 1 : rows.length;
    const page = cursor ? rows.slice(size) : rows.slice(0, size);
    return {
      machine: "visual",
      workspaceId: folder.id,
      agent: program(agentId),
      capabilities: this.#capabilities(),
      rows: page.map(({ minutesAgo, ...row }) => ({
        ...row,
        updatedAt: new Date(VISUAL_NOW - minutesAgo * MINUTE).toISOString(),
      })),
      ...(rows.length > 1 && !cursor && { nextCursor: "2" }),
    } satisfies MethodOutputs[typeof METHODS.list];
  }

  #receipt({ session: { id, turn } }: Kept) {
    return structuredClone({ id, turn });
  }

  #create({ locator, agentId = "opencode", text }: MethodInputs[typeof METHODS.create]) {
    const folder = visualFolder(locator);
    if (!folder) {
      return refuse("workspace_unavailable", "the workspace folder does not exist", METHODS.create);
    }
    const created = kept(50 + this.#sessions.length, undefined, 0, [], {
      folder,
      agentId,
      agent: program(agentId),
      connected: true,
      turn: undefined,
    });
    this.#sessions.push(created);
    return this.#prompt(created, text);
  }

  #open({ id, nativeId, workspaceId, agentId = "opencode" }: MethodInputs[typeof METHODS.open]) {
    let opened = this.#sessions.find(({ session }) =>
      id ? session.id === id : session.nativeId === nativeId && session.agentId === agentId,
    );
    if (!id && opened && opened.session.workspaceId !== workspaceId) {
      return refuse(
        "session_unavailable",
        "the native session belongs to another workspace",
        METHODS.open,
      );
    }
    if (!opened) {
      const folder = workspaceId && visualFolder({ kind: "root", rootId: workspaceId });
      const native = folder && available(agentId, folder.id).find((row) => row.id === nativeId);
      if (!native) {
        return refuse(
          "session_unavailable",
          "the native session is not in this workspace",
          METHODS.open,
        );
      }
      const events = native.title ? [user(native.title)] : [];
      opened = kept(80 + this.#sessions.length, native.title, native.minutesAgo, events, {
        nativeId: native.id,
        agentId,
        agent: program(agentId),
        folder,
        turn: undefined,
      });
      this.#sessions.push(opened);
    }
    opened.session.connected = true;
    return this.#receipt(opened);
  }

  #prompt(kept: Kept, text: string) {
    const { session } = kept;
    session.title ??= text.split("\n")[0]!.slice(0, 200);
    session.updatedAt = new Date(VISUAL_NOW).toISOString();
    session.turn = {
      id: `turn-${String(++this.#turns)}`,
      status: "running",
      cancelRequested: false,
    };
    kept.events.push(user(text));
    void this.#work(kept, session.turn.id);
    return this.#receipt(kept);
  }

  #cancel(kept: Kept) {
    const { turn } = kept.session;
    if (turn?.status === "running") {
      turn.cancelRequested = true;
      kept.questions = [];
      this.#answered?.();
      setTimeout(() => this.#end(kept, turn.id, "cancelled"), 900);
    }
    return this.#receipt(kept);
  }

  #answer(
    { id, permissionId, optionId }: MethodInputs[typeof METHODS.permission],
    operation: string,
  ) {
    const kept = this.#find(id, operation);
    const question = kept.questions.find((question) => question.id === permissionId);
    const option = question?.options.find((option) => option.id === optionId);
    if (!question || !option) {
      return refuse(
        "permission_closed",
        "the original permission is no longer answerable",
        operation,
      );
    }
    kept.questions = kept.questions.filter((open) => open !== question);
    const asked = kept.events.find(({ tool }) => tool?.id === question.toolId)!.tool!;
    asked.answer = option.kind;
    asked.status = option.kind.startsWith("allow") ? "completed" : "failed";
    this.#answered?.();
    if (kept.questions.length === 0 && kept.session.turn?.id === "turn-1") {
      void this.#say(kept, "turn-1", REPLY).then(() => this.#end(kept, "turn-1", "end_turn"));
    }
    return this.#receipt(kept);
  }

  #end(kept: Kept, turnId: string, stopReason: "end_turn" | "cancelled") {
    const { turn } = kept.session;
    if (turn?.id !== turnId || turn.status !== "running") return;
    kept.session.turn = { ...turn, status: "finished", stopReason };
    this.changed();
  }

  #goesOn({ session: { turn } }: Kept, turnId: string) {
    return turn?.id === turnId && turn.status === "running" && !turn.cancelRequested;
  }

  async #say(kept: Kept, turnId: string, text: string, kind: "agent" | "thought" = "agent") {
    const said: Said = { kind, text: "" };
    kept.events.push(said);
    for (const word of text.match(/\S+\s*/g) ?? []) {
      await wait(40);
      if (!this.#goesOn(kept, turnId)) return;
      said.text += word;
      this.changed();
    }
  }

  async #work(kept: Kept, turnId: string) {
    const step = async (said: Said, ms: number) => {
      if (!this.#goesOn(kept, turnId)) return;
      kept.events.push(said);
      this.changed();
      await wait(ms);
      if (said.tool && this.#goesOn(kept, turnId)) said.tool.status = "completed";
      this.changed();
    };
    await wait(700);
    await this.#say(
      kept,
      turnId,
      "Let me see what this is about before I change anything.",
      "thought",
    );
    await step(
      tool(`${turnId}-read`, { kind: "read", title: "read", path: FILE, status: "in_progress" }),
      900,
    );
    if (this.#goesOn(kept, turnId)) {
      const asks = `${turnId}-run`;
      kept.events.push(tool(asks, { kind: "execute", title: "npm test", status: "pending" }));
      kept.questions.push({
        ...RUN,
        id: `${turnId}-ask`,
        toolId: asks,
        input: JSON.stringify({ command: "npm test" }),
      });
      this.changed();
      await new Promise<void>((resolve) => {
        this.#answered = resolve;
      });
    }
    await this.#say(kept, turnId, REPLY);
    this.#end(kept, turnId, "end_turn");
  }
}
