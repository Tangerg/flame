import type {
  MCPServer,
  Page,
  PutRuleRequest,
  Removed,
  Rule,
  RuleTarget,
  Tool,
  ToolSwitch,
} from "@flame/runtime-client/wire";
import { canonicalJSON } from "@frame/sdk/json";
import { VISUAL_APPROVAL_RULES } from "./approvalRulesSnapshot";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

// What the first command meets: a tool changed elsewhere, or a connection that
// closes before the answer. The last one is about the catalog itself.
const VISUAL_TOOL_STATES = ["changed", "lost", "empty"] as const;
export type VisualToolState = (typeof VISUAL_TOOL_STATES)[number];

export const isVisualToolState = (value: string | null): value is VisualToolState =>
  VISUAL_TOOL_STATES.includes(value as VisualToolState);

export type RecordedTool = Pick<Tool, "name"> & Partial<Pick<Tool, "title" | "description">>;

export class VisualTools {
  readonly #offers = new Map<string, Tool[]>();
  #rules: readonly Rule[] = VISUAL_APPROVAL_RULES;
  #state: VisualToolState | undefined;

  constructor(
    state: VisualToolState | undefined,
    private readonly changed: (topic: "tools" | "policy") => void,
  ) {
    this.#state = state;
  }

  offer({ id, name }: Pick<MCPServer, "id" | "name">, tools: readonly RecordedTool[]) {
    if (this.#state === "empty") return;
    this.#offers.set(
      id,
      tools.map((tool, index) => ({
        description: "",
        ...tool,
        name: `${name}_${tool.name}`,
        enabled: index !== 1,
        diagnostic: false,
        identity: {
          origin: "mcp",
          version: "mcp/1",
          fingerprint: "c".repeat(64),
          name: tool.name,
          serverId: id,
        },
        input: {},
        matchFields: [],
        safety: "external",
      })),
    );
    this.changed("tools");
  }

  withdraw(serverId: string) {
    this.#offers.delete(serverId);
    this.changed("tools");
  }

  offered(serverId: string): number {
    return this.#offers.get(serverId)?.length ?? 0;
  }

  list(): Page<Tool> {
    return { items: [...this.#offers.values()].flat() };
  }

  setEnabled({ tool, enabled }: ToolSwitch): ToolSwitch {
    return this.#command("tools", "source_changed", () => {
      const key = canonicalJSON(tool);
      for (const [server, tools] of this.#offers)
        this.#offers.set(
          server,
          tools.map((other) =>
            canonicalJSON(other.identity) === key ? { ...other, enabled } : other,
          ),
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
    if (rule?.version !== version)
      throw new VisualRefusal(
        "version_conflict",
        "The rule was changed or removed after it was read.",
        true,
      );
    return rule;
  }

  #command<T>(
    topic: "tools" | "policy",
    conflict: "source_changed" | "version_conflict",
    run: () => T,
  ): T {
    const mishap = this.#state;
    this.#state = undefined;
    if (mishap === "changed")
      throw new VisualRefusal(conflict, "The tool changed after it was read.", true);
    const value = run();
    this.changed(topic);
    if (mishap === "lost") throw new VisualLostReply(value);
    return value;
  }
}
