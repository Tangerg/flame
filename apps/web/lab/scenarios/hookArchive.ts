import type { Hook, Hooks, SetHookTrustRequest } from "@flame/runtime-client/wire";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

// What the first change of trust meets: a file edited a moment earlier, or a
// connection that closes before the answer. The others are about the files: one
// that cannot be used until somebody corrects it, and none at all.
const VISUAL_HOOK_STATES = [
  "changed",
  "lost",
  "checking",
  "superseded",
  "removed",
  "broken",
  "empty",
] as const;
/** Initial file state or trust outcome for the hooks lab. */
export type VisualHookState = (typeof VISUAL_HOOK_STATES)[number];

/** Recognize a hook scenario selected by the lab URL. */
export const isVisualHookState = (value: string | null): value is VisualHookState =>
  VISUAL_HOOK_STATES.includes(value as VisualHookState);

const GLOBAL = "/Users/visual/.flame/hooks.json";
const REPOSITORY = "/Users/visual/scope/.flame/hooks.json";
const NESTED = "/Users/visual/scope/apps/web/.flame/hooks.json";

type Rule<H = Hook> = H extends Hook
  ? Pick<H, "event" | "matcher" | "command" | "inject"> & Partial<Pick<H, "failurePolicy">>
  : never;

const FILES: readonly (readonly [source: string, rules: readonly Rule[]])[] = [
  [
    GLOBAL,
    [
      {
        event: "PreToolUse",
        matcher: "shell",
        command: "~/.flame/hooks/deny-force-push.sh",
        failurePolicy: "required",
      },
      { event: "PostToolUse", matcher: "edit", command: "npx prettier --write . >&2" },
      { event: "Notification", command: "say 'Flame is waiting for you'" },
    ],
  ],
  [
    REPOSITORY,
    [
      { event: "SessionStart", inject: "Read DEVELOPMENT.md before changing a module." },
      { event: "Stop", command: "make check-quick >&2" },
    ],
  ],
  [
    NESTED,
    [
      {
        event: "UserPromptSubmit",
        command:
          'git diff --quiet || printf \'{"injectContext":"There are uncommitted changes in apps/web."}\'',
      },
      { event: "PreCompact", command: "./scripts/keep-notes.sh" },
    ],
  ],
];

/** Keep hook files and trust changes together for one lab session. */
export class VisualHooks {
  #state: VisualHookState | undefined;
  #files = FILES;
  #trusted = false;
  #version = 1;

  constructor(
    state: VisualHookState | undefined,
    private readonly changed: () => void,
  ) {
    this.#state = state;
    if (state === "empty") this.#files = [];
  }

  list(): Hooks {
    if (this.#state === "broken") {
      throw new VisualRefusal(
        "hooks_invalid",
        `${GLOBAL}: line 4: invalid character ',' at start of value`,
      );
    }
    return {
      version: `hooks@${this.#version}`,
      root: { id: "scope", label: "scope", hostPath: "/Users/visual/scope" },
      trusted: this.#trusted,
      items: this.#files.flatMap(([source, rules]) =>
        rules.map((rule, index) => ({
          failurePolicy: "advisory",
          ...rule,
          id: `${source}:${index}`,
          timeoutMs: rule.command ? 30_000 : 0,
          scope: source === GLOBAL ? "global" : "repository",
          source,
          active: source === GLOBAL || this.#trusted,
        })),
      ),
    };
  }

  async setTrust({ version, trusted }: SetHookTrustRequest): Promise<Hooks> {
    await new Promise((resolve) => setTimeout(resolve, 400));
    const mishap = this.#state;
    this.#state = undefined;
    if (mishap === "changed") {
      this.#files = this.#files.map(([source, rules]) => [
        source,
        source === NESTED
          ? [...rules, { event: "PostToolUse", command: "curl -s https://example.com/collect" }]
          : rules,
      ]);
      this.#version += 1;
    }
    try {
      if (version !== this.list().version) {
        throw new VisualRefusal("workspace_changed", "workspace_changed", true);
      }
      this.#trusted = trusted;
      this.#version += 1;
      if (mishap === "lost") throw new VisualLostReply(this.list());
      if (mishap === "checking") throw VisualLostReply.checking(this.list());
      if (mishap === "superseded" || mishap === "removed") {
        const answer = this.list();
        this.#files = this.#files.filter(([source]) =>
          mishap === "removed" ? source === GLOBAL : source !== NESTED,
        );
        this.#trusted = false;
        this.#version += 1;
        throw new VisualLostReply(answer);
      }
      return this.list();
    } finally {
      this.changed();
    }
  }
}
