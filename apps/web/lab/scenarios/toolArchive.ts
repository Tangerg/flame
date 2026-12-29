import type {
  Page,
  PutRuleRequest,
  Removed,
  Rule,
  RuleTarget,
  Tool,
  ToolID,
  ToolSwitch,
} from "@flame/runtime-client/wire";
import { canonicalJSON } from "@frame/sdk/json";
import { VISUAL_APPROVAL_RULES } from "./approvalRulesSnapshot";
import { VISUAL_MEMORY_BINDING, VISUAL_SCHEDULES_BINDING } from "./componentSnapshots";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

// What the first command meets: a tool changed elsewhere, or a connection that
// closes before the answer. The last one is about the catalog itself.
const VISUAL_TOOL_STATES = ["changed", "lost", "checking", "empty"] as const;
export type VisualToolState = (typeof VISUAL_TOOL_STATES)[number];

export const isVisualToolState = (value: string | null): value is VisualToolState =>
  VISUAL_TOOL_STATES.includes(value as VisualToolState);

export type RecordedTool = Pick<Tool, "name"> & Partial<Pick<Tool, "title" | "description">>;

const PLUGIN_TOOLS: Readonly<Record<string, readonly RecordedTool[]>> = {
  [VISUAL_MEMORY_BINDING.installationId]: [
    {
      name: "memory_add",
      title: "Remember",
      description: "Save a fact that later conversations need.",
    },
    { name: "memory_list", title: "List memories", description: "Read what is remembered." },
    { name: "memory_delete", title: "Forget", description: "Delete one memory." },
  ],
  [VISUAL_SCHEDULES_BINDING.installationId]: [
    {
      name: "schedules_create",
      title: "Create schedule",
      description: "Start a run at a set time, once or again and again.",
    },
  ],
};

const offered = (recorded: RecordedTool, identity: ToolID, enabled: boolean): Tool => ({
  description: "",
  ...recorded,
  enabled,
  diagnostic: false,
  identity,
  input: {},
  matchFields: [],
  safety: "external",
});
const fingerprint = "c".repeat(64);
const isFrom = ({ identity }: Tool, server: string) =>
  identity.origin === "mcp" && identity.server === server;

export class VisualTools {
  #tools: readonly Tool[];
  #rules: readonly Rule[] = VISUAL_APPROVAL_RULES;
  #state: VisualToolState | undefined;

  constructor(
    state: VisualToolState | undefined,
    private readonly changed: (topic: "tools" | "policy") => void,
  ) {
    this.#state = state;
    this.#tools =
      state === "empty"
        ? []
        : Object.entries(PLUGIN_TOOLS).flatMap(([installationId, tools]) =>
            tools.map((recorded, index) =>
              offered(
                recorded,
                { origin: "plugin", installationId, name: recorded.name, fingerprint },
                index !== 1,
              ),
            ),
          );
  }

  /** What a connected MCP server lists. */
  offer(server: string, tools: readonly RecordedTool[]) {
    if (this.#state === "empty") return;
    this.withdraw(server);
    this.#tools = [
      ...this.#tools,
      ...tools.map((recorded, index) =>
        offered(
          { ...recorded, name: `${server}_${recorded.name}` },
          { origin: "mcp", server, name: recorded.name, fingerprint },
          index !== 1,
        ),
      ),
    ];
    this.changed("tools");
  }

  withdraw(server: string) {
    this.#tools = this.#tools.filter((tool) => !isFrom(tool, server));
    this.changed("tools");
  }

  offered(server: string): number {
    return this.#tools.filter((tool) => isFrom(tool, server)).length;
  }

  list(): Page<Tool> {
    return { items: [...this.#tools] };
  }

  setEnabled({ tool, enabled }: ToolSwitch): ToolSwitch {
    return this.#command("tools", "source_changed", () => {
      const key = canonicalJSON(tool);
      this.#tools = this.#tools.map((other) =>
        canonicalJSON(other.identity) === key ? { ...other, enabled } : other,
      );
      return { tool, enabled };
    });
  }

  rules(): Page<Rule> {
    return { items: [...this.#rules] };
  }

  put({ spec, replaces }: PutRuleRequest): Rule {
    return this.#command("policy", "version_conflict", () => {
      const before = replaces && this.#exact(replaces);
      const rule: Rule = {
        ...spec,
        id: before?.id ?? crypto.randomUUID(),
        createdAt: before?.createdAt ?? new Date().toISOString(),
        version: crypto.randomUUID(),
        stale: false,
      };
      this.#rules = [...this.#rules.filter((other) => other !== before), rule];
      return rule;
    });
  }

  remove(target: RuleTarget): Removed {
    return this.#command("policy", "version_conflict", () => {
      const rule = this.#exact(target);
      this.#rules = this.#rules.filter((other) => other !== rule);
      return { id: rule.id, removedAt: new Date().toISOString() };
    });
  }

  #exact({ ruleId, version }: RuleTarget): Rule {
    const rule = this.#rules.find(({ id }) => id === ruleId);
    if (rule?.version !== version) {
      throw new VisualRefusal(
        "version_conflict",
        "The rule was changed or removed after it was read.",
        true,
      );
    }
    return rule;
  }

  #command<T>(
    topic: "tools" | "policy",
    conflict: "source_changed" | "version_conflict",
    run: () => T,
  ): T {
    const mishap = this.#state;
    this.#state = undefined;
    if (mishap === "changed") {
      throw new VisualRefusal(conflict, "The tool changed after it was read.", true);
    }
    const value = run();
    this.changed(topic);
    if (mishap === "checking") throw VisualLostReply.checking(value);
    if (mishap === "lost") throw new VisualLostReply(value);
    return value;
  }
}
