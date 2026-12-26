import type { WorkbenchContext } from "@flame/component-sdk";
import type { MutationPromise } from "@flame/runtime-client";
import type { Rule, Tool } from "@flame/runtime-client/wire";
import { canonicalJSON } from "@frame/sdk/json";

type Runtime = WorkbenchContext["runtime"];

/** What offers a tool. Every read makes its sources anew, one for all their tools. */
export interface Source {
  readonly id: string;
  readonly kind: "plugin" | "server";
  readonly title: string;
  readonly localizedTitles?: Readonly<Record<string, string>>;
}

export interface OfferedTool extends Tool {
  readonly source: Source;
  /** What the user decided about every call of it. */
  readonly rule?: Rule;
}

export async function readTools(
  { tools, rules, plugins }: Runtime,
  signal: AbortSignal,
): Promise<OfferedTool[]> {
  const [listed, decisions, installations] = await Promise.all([
    tools.list({}, signal).autoPagingToArray(),
    rules.list({}, signal).autoPagingToArray(),
    plugins.list({}, signal).autoPagingToArray(),
  ]);
  const decided = new Map(
    decisions
      .filter(
        ({ scope, subject }) => scope === "global" && subject.kind === "all",
      )
      .map((rule) => [canonicalJSON(rule.tool), rule]),
  );
  const installed = new Map<string, Source>(
    installations.map(({ id, selected: { title, localizedTitles } }) => [
      id,
      { id, kind: "plugin", title, localizedTitles },
    ]),
  );
  const servers = new Map<string, Source>();
  const sourceOf = ({ identity }: Tool) => {
    if (identity.origin === "builtin") return undefined;
    if (identity.origin === "plugin")
      return installed.get(identity.installationId);
    const { server } = identity;
    const known = servers.get(server);
    if (known) return known;
    const source = { id: server, kind: "server", title: server } as const;
    servers.set(server, source);
    return source;
  };
  return listed.flatMap((tool) => {
    const source = sourceOf(tool);
    // A plugin that was just installed is named by the read that follows.
    if (!source) return [];
    const rule = decided.get(canonicalJSON(tool.identity));
    return [{ ...tool, source, rule }];
  });
}

type Change = Pick<OfferedTool, "enabled"> | Pick<OfferedTool, "rule">;

/** An answer says nothing about a tool that was read again after the command was sent. */
export const changeTool = (
  tools: readonly OfferedTool[],
  sent: OfferedTool,
  change: Change,
) =>
  tools.map((tool) =>
    tool.source === sent.source && tool.name === sent.name
      ? { ...tool, ...change }
      : tool,
  );

export interface ToolCommand {
  readonly change: Promise<Change>;
  /** Asks what became of it. */
  check(signal: AbortSignal): ToolCommand;
}

const toolCommand = <Answer>(
  answer: MutationPromise<Answer>,
  change: (answer: Answer) => Change,
): ToolCommand => ({
  change: answer.then(change),
  check: (signal) => toolCommand(answer.retry({ signal }), change),
});

interface ToolSwitch {
  isOn(tool: OfferedTool): boolean;
  turn(runtime: Runtime, tool: OfferedTool, on: boolean): ToolCommand;
}

const enabled: ToolSwitch = {
  isOn: (tool) => tool.enabled,
  turn: ({ tools }, { identity }, on) =>
    toolCommand(
      tools.setEnabled({ tool: identity, enabled: on }),
      ({ enabled }) => ({ enabled }),
    ),
};

const autoApprove: ToolSwitch = {
  isOn: ({ rule }) => rule?.decision === "allow",
  turn: ({ rules }, { identity, rule }, on) => {
    const current = rule && { ruleId: rule.id, version: rule.version };
    if (!on)
      return toolCommand(rules.remove(current!), () => ({ rule: undefined }));
    return toolCommand(
      rules.put({
        replaces: current,
        spec: {
          tool: identity,
          scope: "global",
          subject: { kind: "all" },
          decision: "allow",
        },
      }),
      (rule) => ({ rule }),
    );
  },
};

export const SWITCHES = { enabled, autoApprove };
export type SwitchName = keyof typeof SWITCHES;
