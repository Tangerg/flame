import type {
  Executable,
  MCPAuthDetail,
  MCPAuthorization,
  MCPAuthorizationRequest,
  MCPConnection,
  MCPConnectionWrite,
  MCPExposure,
  MCPServer,
  MCPServerDraft,
  MCPServerTarget,
  MCPTool,
  Page,
  PROBLEM_CODES,
  Probe,
  PutRuleRequest,
  RemoveRuleRequest,
  Removed,
  Rule,
  RuleSet,
  SecretEdit,
  SecretState,
  SetMCPToolExposureRequest,
  TestMCPServerRequest,
  Tool,
  UpdateMCPServerRequest,
} from "@flame/runtime-client/wire";
import { VISUAL_APPROVAL_RULES } from "./approvalRulesSnapshot";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

// What the first command meets: a server changed elsewhere, or a connection that
// closes before the answer. A denied sign-in ends without a connection. The last
// two are about the directory itself.
const VISUAL_MCP_STATES = ["changed", "lost", "denied", "empty", "many"] as const;
export type VisualMcpState = (typeof VISUAL_MCP_STATES)[number];

export const isVisualMcpState = (value: string | null): value is VisualMcpState =>
  VISUAL_MCP_STATES.includes(value as VisualMcpState);

const SECRET: SecretState = { configured: true };
const RELEASE = { installationId: "77777777-7777-4777-8777-777777777777", release: "d".repeat(64) };
const PROGRAMS: readonly Executable[] = [
  { id: "program-npx", version: "v1", label: "npx", enabled: true },
  { id: "program-uvx", version: "v1", label: "uvx", enabled: true },
  { id: "program-docker", version: "v1", label: "docker", enabled: false },
];

const server = (name: string, connection: MCPConnection, about: Partial<MCPServer>): MCPServer => ({
  id: `user:${name}`,
  origin: "user",
  editable: true,
  enabled: true,
  name,
  description: "",
  version: `${name}@1`,
  handshakeMs: 30_000,
  connection,
  state: "disconnected",
  ...about,
});

const SIGN_IN_REQUIRED = {
  state: "authorizationRequired",
  problem: {
    code: "mcp_authorization_required",
    message: "Sign-in required",
    recovery: "reauthorize",
  },
} as const;
const UNREACHABLE = {
  state: "failed",
  problem: { code: "mcp_dial_failed", message: "MCP connection failed", recovery: "review" },
} as const;

const DIRECTORY: readonly MCPServer[] = [
  server(
    "github",
    { transport: "http", url: "https://api.githubcopilot.com/mcp/" },
    { description: "Issues, pull requests and code search.", ...SIGN_IN_REQUIRED },
  ),
  server(
    "linear",
    {
      transport: "http",
      url: "https://mcp.linear.app/mcp",
      authorization: SECRET,
      headers: { "x-workspace": SECRET, "x-team": SECRET },
    },
    { state: "ready", toolCount: 6 },
  ),
  server(
    "postgres",
    {
      transport: "stdio",
      executable: PROGRAMS[0]!,
      env: { DATABASE_URL: SECRET },
    },
    { description: "Read-only access to the staging database.", ...UNREACHABLE },
  ),
  server(
    "browser-automation",
    { transport: "stdio", executable: PROGRAMS[1]! },
    { enabled: false, state: "disabled" },
  ),
  {
    ...server("figma", { transport: "http", url: "https://mcp.figma.com/mcp" }, {}),
    id: `installation:${RELEASE.installationId}:figma`,
    origin: "installation",
    editable: false,
    release: RELEASE,
    state: "ready",
    toolCount: 3,
  },
];

const LINEAR_TOOLS: readonly Pick<MCPTool, "name" | "title" | "description">[] = [
  {
    name: "create_issue",
    title: "Create issue",
    description: "Create a Linear issue in the chosen team.",
  },
  { name: "get_issue", title: "Get issue", description: "Read one issue with its comments." },
  {
    name: "list_issues",
    title: "List issues",
    description:
      "List the issues of a team, project or assignee. Filters by state, label and cycle, and returns fifty issues a page with a cursor for the next one.",
  },
  { name: "list_projects", description: "List the projects of the workspace." },
  { name: "search_documentation" },
  { name: "update_issue", title: "Update issue", description: "Change an issue’s fields." },
];

const namedTools = (count: number) =>
  Array.from({ length: count }, (_, index) => ({
    name: `tool_${String(index + 1).padStart(2, "0")}`,
    description: `Recorded tool ${index + 1}.`,
  }));

const refuse = (code: keyof typeof PROBLEM_CODES, message: string): never => {
  throw new VisualRefusal(code, message, true);
};

const later = (delay: number, run: () => void) => void setTimeout(run, delay);

/** The Runtime keeps an unnamed secret only for the exact recipient that received it. */
function editedSlots(
  previous: Record<string, SecretState> = {},
  edits: Record<string, SecretEdit> = {},
  sameRecipient: boolean,
): Record<string, SecretState> | undefined {
  const slots: Record<string, SecretState> = {};
  for (const [name, edit] of Object.entries(edits)) if (edit.op !== "clear") slots[name] = SECRET;
  for (const name of Object.keys(previous)) {
    if (name in edits) continue;
    if (!sameRecipient) refuse("secret_invalid", "A stored value belongs to another recipient.");
    slots[name] = SECRET;
  }
  return Object.keys(slots).length ? slots : undefined;
}

function connected(change: MCPConnectionWrite, previous?: MCPConnection): MCPConnection {
  if (change.transport === "http") {
    const before = previous?.transport === "http" ? previous : undefined;
    const same = before?.url === change.url;
    const keeps = change.authorization === undefined && before?.authorization?.configured;
    if (keeps && !same) refuse("secret_invalid", "The stored token belongs to another recipient.");
    return {
      transport: "http",
      url: change.url,
      ...((keeps || change.authorization?.op === "set") && { authorization: SECRET }),
      headers: editedSlots(before?.headers, change.headers, same),
    };
  }
  const before = previous?.transport === "stdio" ? previous : undefined;
  const executable =
    PROGRAMS.find(({ id }) => id === change.executable.id) ??
    refuse("launch_forbidden", "The program is not allowed.");
  // The arguments it was saved with are never told, so no launch counts as the same one here.
  return {
    transport: "stdio",
    executable,
    workspaceId: change.workspaceId,
    env: editedSlots(before?.env, change.env, false),
  };
}

export class VisualMcp {
  #servers: MCPServer[];
  readonly #tools = new Map<string, MCPTool[]>();
  readonly #attempts = new Map<string, MCPAuthDetail>();
  #rules = structuredClone(VISUAL_APPROVAL_RULES);
  #state: VisualMcpState | undefined;

  constructor(
    state: VisualMcpState | undefined,
    private readonly changed: (topic: "mcp" | "policy") => void,
  ) {
    this.#state = state;
    this.#servers = state === "empty" ? [] : structuredClone([...DIRECTORY]);
    for (const { id, name, toolCount } of this.#servers)
      this.#offer(
        id,
        name === "linear" ? LINEAR_TOOLS : namedTools(state === "many" ? 60 : (toolCount ?? 0)),
      );
  }

  servers(): Page<MCPServer> {
    return { items: structuredClone(this.#servers) };
  }

  tools(serverId: string): Page<MCPTool> {
    return { items: structuredClone(this.#tools.get(serverId) ?? []) };
  }

  programs(): Page<Executable> {
    return { items: [...PROGRAMS] };
  }

  /** The identities that approval rules name. */
  catalog(): Page<Tool> {
    return {
      items: [...this.#tools.values()].flat().map((tool) => ({
        available: tool.available,
        description: tool.description ?? "",
        diagnostic: false,
        identity: {
          origin: "mcp",
          version: "mcp/1",
          fingerprint: "c".repeat(64),
          name: tool.name,
          serverId: tool.serverId,
        },
        input: {},
        matchFields: [],
        name: tool.modelName,
        safety: "external",
      })),
    };
  }

  rules(): RuleSet {
    return structuredClone(this.#rules);
  }

  putRule({ rulesVersion, ruleId, spec }: PutRuleRequest): Rule {
    if (rulesVersion !== this.#rules.version)
      return refuse("version_conflict", "The rules changed since they were read.");
    const { tool, scope, subject, decision } = spec;
    const id = ruleId ?? crypto.randomUUID();
    const rule: Rule = {
      id,
      tool,
      scope,
      subject,
      decision,
      stale: false,
      version: crypto.randomUUID(),
      createdAt: new Date().toISOString(),
    };
    this.#keepRules([...this.#rules.items.filter((other) => other.id !== id), rule]);
    return rule;
  }

  removeRule({ ruleId, version }: RemoveRuleRequest): Removed {
    const rule = this.#rules.items.find(({ id }) => id === ruleId);
    if (rule?.version !== version)
      return refuse("version_conflict", "The rule changed since it was read.");
    this.#keepRules(this.#rules.items.filter((other) => other !== rule));
    return { id: ruleId, removedAt: new Date().toISOString() };
  }

  async test({ draft, serverId }: TestMCPServerRequest): Promise<Probe> {
    await new Promise((resolve) => setTimeout(resolve, 600));
    const connection = draft?.connection ?? this.#find(serverId!).connection;
    return {
      state: this.#reaches(connection) ? "reachable" : "failed",
      target: { type: "MCPServer", id: serverId ?? draft!.name },
      capabilities: [],
      checkedAt: new Date().toISOString(),
    };
  }

  create({ name, description = "", enabled, handshakeMs, connection }: MCPServerDraft): MCPServer {
    return this.#command(() => {
      if (this.#servers.some((other) => other.origin === "user" && other.name === name))
        return refuse("server_exists", "A server with that name is already configured.");
      const created = server(name, connected(connection), { description, enabled, handshakeMs });
      this.#servers = [...this.#servers, created];
      return this.#connect(created);
    });
  }

  update({ serverId, version, connection, ...change }: UpdateMCPServerRequest): MCPServer {
    return this.#command(() => {
      const current = this.#exact(serverId, version);
      const next = this.#replace(current, {
        ...change,
        ...(connection && { connection: connected(connection, current.connection) }),
        version: this.#following(current),
      });
      if (!next.enabled) return this.#replace(next, { state: "disabled", toolCount: undefined });
      return connection || !current.enabled ? this.#connect(next) : next;
    });
  }

  delete({ serverId, version }: MCPServerTarget): Removed {
    return this.#command(() => {
      const current = this.#exact(serverId, version);
      this.#servers = this.#servers.filter((other) => other !== current);
      this.#tools.delete(serverId);
      return { id: serverId, removedAt: new Date().toISOString() };
    });
  }

  reconnect({ serverId, version }: MCPServerTarget): MCPServer {
    return this.#command(() => this.#connect(this.#exact(serverId, version)));
  }

  setExposure({ toolId, serverId, version, enabled }: SetMCPToolExposureRequest): MCPExposure {
    return this.#command(() => {
      const tool = this.#tools.get(serverId)?.find(({ id }) => id === toolId);
      if (tool?.exposure.version !== version)
        return refuse("source_changed", "The tool changed since it was read.");
      tool.exposure = {
        ...tool.exposure,
        enabled,
        effective: enabled,
        version: crypto.randomUUID(),
      };
      return structuredClone(tool.exposure);
    });
  }

  authorize({ serverId, version }: MCPServerTarget): MCPAuthorization {
    return this.#command((mishap) => {
      const current = this.#exact(serverId, version);
      const now = Date.now();
      const attempt: MCPAuthorization = {
        id: `mcpauth_${crypto
          .randomUUID()
          .replace(/[^a-f2-7]/gu, "")
          .toUpperCase()
          .padEnd(26, "A")}`,
        serverId,
        state: "pending",
        version: "1",
        createdAt: new Date(now).toISOString(),
        expiresAt: new Date(now + 600_000).toISOString(),
      };
      const advance = (next: Partial<MCPAuthorization>, authorizationUrl?: string) => {
        const detail = this.#attempts.get(attempt.id)!;
        this.#attempts.set(attempt.id, {
          attempt: { ...detail.attempt, ...next },
          ...(authorizationUrl && { authorizationUrl }),
        });
        this.changed("mcp");
      };
      this.#attempts.set(attempt.id, { attempt });
      this.#replace(current, {
        currentAttemptId: attempt.id,
        state: "connecting",
        problem: undefined,
      });
      later(500, () => advance({ state: "authorizing" }, "https://example.invalid/authorize"));
      later(6_000, () => {
        const finishedAt = new Date().toISOString();
        if (mishap === "denied") {
          this.#replace(this.#find(serverId), UNREACHABLE);
          advance({ state: "denied", finishedAt });
        } else {
          advance({ state: "connected", finishedAt });
          this.#connect(this.#find(serverId));
        }
      });
      return attempt;
    });
  }

  authorization({ attemptId }: MCPAuthorizationRequest): MCPAuthDetail {
    return this.#attempts.get(attemptId) ?? refuse("auth_expired", "The sign-in attempt is gone.");
  }

  #command<T>(run: (mishap: VisualMcpState | undefined) => T): T {
    const mishap = this.#state;
    if (mishap !== "many") this.#state = undefined;
    if (mishap === "changed")
      this.#servers = this.#servers.map((other) => ({
        ...other,
        description: `${other.description} Edited elsewhere.`.trim(),
        version: this.#following(other),
      }));
    try {
      const value = run(mishap);
      if (mishap === "lost") throw new VisualLostReply(value);
      return value;
    } finally {
      this.changed("mcp");
    }
  }

  #reaches(connection: MCPConnection | MCPConnectionWrite): boolean {
    return connection.transport === "stdio" || !new URL(connection.url).host.endsWith("invalid");
  }

  #connect(current: MCPServer): MCPServer {
    const { problem: _, toolCount: __, ...kept } = current;
    const connecting = this.#swap(current, { ...kept, state: "connecting" });
    later(900, () => {
      const found = this.#servers.find(({ id }) => id === current.id);
      if (found?.state !== "connecting") return;
      if (this.#reaches(found.connection)) {
        if (!this.#tools.get(found.id)?.length) this.#offer(found.id, namedTools(4));
        this.#replace(found, { state: "ready", toolCount: this.#tools.get(found.id)!.length });
      } else {
        this.#replace(found, UNREACHABLE);
      }
      this.changed("mcp");
    });
    return connecting;
  }

  #offer(serverId: string, tools: readonly Pick<MCPTool, "name" | "title" | "description">[]) {
    this.#tools.set(
      serverId,
      tools.map((about, index) => {
        const id = `mcp:${serverId}:${about.name}`;
        const enabled = index !== 1;
        return {
          ...about,
          id,
          serverId,
          modelName: about.name,
          conflicts: [],
          available: true,
          exposure: { serverId, toolId: id, version: "v1", enabled, effective: enabled },
        };
      }),
    );
  }

  #keepRules(items: Rule[]) {
    this.#rules = { items, version: crypto.randomUUID() };
    this.changed("policy");
  }

  #find(serverId: string): MCPServer {
    return (
      this.#servers.find(({ id }) => id === serverId) ??
      refuse("not_found", "The server is not configured.")
    );
  }

  #exact(serverId: string, version: string): MCPServer {
    const found = this.#find(serverId);
    if (found.version !== version)
      refuse("version_conflict", "The server changed since it was read.");
    return found;
  }

  #following({ name, version }: MCPServer): string {
    return `${name}@${Number(version.split("@")[1]) + 1}`;
  }

  #replace(current: MCPServer, change: Partial<MCPServer>): MCPServer {
    return this.#swap(current, { ...current, ...change });
  }

  #swap(current: MCPServer, next: MCPServer): MCPServer {
    this.#servers = this.#servers.map((other) => (other.id === current.id ? next : other));
    return next;
  }
}
