import {
  mutationSettlementIsUnknown,
  isErrorType,
  type ComponentSource,
  observeRuntimeSnapshot,
} from "@flame/component-sdk";
import type {
  RuleSet,
  MCPServer,
  MCPAuthorization,
  MCPAuthDetail,
  MCPServerTarget,
  MCPTool,
  Probe,
  ToolID,
  Executable,
  Workspace,
} from "@flame/runtime-client/wire";
import { MCPServerEdit } from "./draft";
import { parseMcpImport, type LaunchSelection } from "./import";
import {
  CommandBatch,
  type CommandStep,
  type SettingsContext,
} from "./command";

export type Read<T> =
  | { phase: "loading"; data?: T }
  | { phase: "ready"; data: T }
  | { phase: "failed"; data?: T; error: unknown };
type Command =
  | { readonly phase: "running" }
  /** It was never answered. `checking` asks what became of it. */
  | {
      readonly phase: "unknown";
      readonly error: unknown;
      readonly checking?: boolean;
    };
type ActiveCommand = Command & { readonly batch: CommandBatch };
export type Feedback =
  | { kind: "error"; error: unknown }
  | { kind: "tested"; outcome: Probe["state"] };
interface AuthorizationObservation {
  server: string;
  attemptId: string;
  read: Read<MCPAuthDetail>;
}

export function shouldObserveAuthorization(
  observation: AuthorizationObservation,
): boolean {
  return (
    observation.read.data === undefined ||
    !observation.read.data.attempt.finishedAt
  );
}

interface Snapshot {
  servers: Read<MCPServer[]>;
  tools: ReadonlyMap<string, Read<MCPTool[]>>;
  identities: Read<ToolID[]>;
  launch: Read<{ programs: Executable[]; workspaces: Workspace[] }>;
  rules: Read<RuleSet>;
  drafts: ReadonlyMap<string, MCPServerEdit>;
  commands: ReadonlyMap<string, Command>;
  feedback: ReadonlyMap<string, Feedback>;
  probing: Pick<ReadonlySet<string>, "has">;
  authorizations: ReadonlyMap<string, AuthorizationObservation>;
  importText: string;
  importProgress?: CommandBatch["progress"];
  observationFailure?: { error: unknown };
}
interface SettingsState extends Snapshot {
  commands: ReadonlyMap<string, ActiveCommand>;
  probing: ReadonlyMap<string, AbortController>;
}
const ADD = "add";
export const IMPORT = "import";
export const editorKey = (server?: string) => (server ? server : ADD);
export const toolPolicyKey = (server: string) => `tools:${server}`;
const initial = (): SettingsState => ({
  servers: { phase: "loading" },
  tools: new Map(),
  identities: { phase: "loading" },
  launch: { phase: "loading" },
  rules: { phase: "loading" },
  drafts: new Map(),
  commands: new Map(),
  feedback: new Map(),
  probing: new Map(),
  authorizations: new Map(),
  importText: "",
});

export class MCPSettings {
  readonly #source: ComponentSource;
  readonly #listeners = new Set<() => void>();
  readonly #reads = new Map<string, AbortController>();
  #snapshot = initial();
  #import?: CommandBatch;
  constructor(source: ComponentSource) {
    source.signal.throwIfAborted();
    this.#source = source;
    source.signal.addEventListener(
      "abort",
      () => {
        for (const read of this.#reads.values()) read.abort();
        this.#reads.clear();
        this.#import = undefined;
        this.#snapshot = initial();
        this.#publish();
      },
      { once: true },
    );
  }
  getSnapshot = (): Snapshot => this.#snapshot;
  subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };
  observe(context: SettingsContext) {
    this.#assert(context);
    if (this.#snapshot.observationFailure) {
      this.#snapshot = { ...this.#snapshot, observationFailure: undefined };
      this.#publish();
    }
    const stop = observeRuntimeSnapshot(
      {
        runtime: context.runtime,
        signal: AbortSignal.any([context.signal, this.#source.signal]),
        track: context.track,
      },
      { topics: [{ name: "mcp" }, { name: "policy" }] },
      (signal) => this.refresh(context, signal),
      (error) => {
        this.#snapshot = { ...this.#snapshot, observationFailure: { error } };
        this.#publish();
      },
    );
    return () => {
      stop();
      for (const server of this.#snapshot.authorizations.keys())
        this.#reads.get(`authorization:${server}`)?.abort();
      this.#snapshot = { ...this.#snapshot, authorizations: new Map() };
    };
  }
  refresh(context: SettingsContext, signal = context.signal) {
    this.readServers(context, signal);
    this.readRules(context, signal);
    for (const authorization of this.#snapshot.authorizations.values())
      if (shouldObserveAuthorization(authorization))
        this.#readAuthorization(context, authorization, signal);
    const servers = this.#snapshot.servers.data;
    for (const server of servers ?? [])
      if (this.#snapshot.tools.has(server.id))
        this.readTools(context, server.id, signal);
  }
  readServers(context: SettingsContext, signal = context.signal) {
    this.#read(
      context,
      "servers",
      signal,
      this.#snapshot.servers,
      async (signal) =>
        context.runtime.mcp.servers({}, signal).autoPagingToArray(),
      (servers) => {
        this.#snapshot = { ...this.#snapshot, servers };
        if (servers.phase === "ready") {
          for (const server of servers.data) {
            const id = server.currentAttemptId;
            if (
              id &&
              id !== this.#snapshot.authorizations.get(server.id)?.attemptId
            ) {
              this.#observeAttempt(context, server.id, id, signal);
            }
          }
        }
      },
    );
  }
  readLaunch(context: SettingsContext) {
    this.#read(
      context,
      "launch",
      context.signal,
      this.#snapshot.launch,
      async (signal) => {
        const [programs, workspaces] = await Promise.all([
          context.runtime.host.executables({}, signal).autoPagingToArray(),
          context.runtime.workspaces.list({}, signal).autoPagingToArray(),
        ]);
        return { programs, workspaces };
      },
      (launch) => {
        this.#snapshot = { ...this.#snapshot, launch };
      },
    );
  }
  readRules(context: SettingsContext, signal = context.signal) {
    this.#read(
      context,
      "identities",
      signal,
      this.#snapshot.identities,
      async (signal) =>
        (await context.runtime.tools.list({}, signal).autoPagingToArray())
          .map((tool) => tool.identity)
          .filter((id) => id.origin === "mcp"),
      (identities) => {
        this.#snapshot = { ...this.#snapshot, identities };
      },
    );
    this.#read(
      context,
      "rules",
      signal,
      this.#snapshot.rules,
      async (signal) => {
        const rules = context.runtime.rules.list({}, signal);
        const { version } = await rules;
        return { version, items: await rules.autoPagingToArray() };
      },
      (rules) => {
        this.#snapshot = { ...this.#snapshot, rules };
      },
    );
  }
  readTools(context: SettingsContext, server: string, signal = context.signal) {
    const key = server;
    this.#read(
      context,
      `tools:${key}`,
      signal,
      this.#snapshot.tools.get(key),
      async (signal) =>
        context.runtime.mcp
          .tools({ serverId: server }, signal)
          .autoPagingToArray(),
      (read) => {
        this.#snapshot = {
          ...this.#snapshot,
          tools: new Map(this.#snapshot.tools).set(key, read),
        };
      },
    );
  }
  edit(context: SettingsContext, key: string, draft: MCPServerEdit) {
    this.#assert(context);
    this.#snapshot.probing.get(key)?.abort();
    this.#snapshot = {
      ...this.#snapshot,
      drafts: new Map(this.#snapshot.drafts).set(key, draft),
    };
    this.#feedback(key);
    this.#publish();
  }
  discardDraft(context: SettingsContext, key: string) {
    this.#assert(context);
    this.#snapshot.probing.get(key)?.abort();
    this.#removeDraft(key);
    this.#feedback(key);
    this.#publish();
  }
  save(context: SettingsContext, draft: MCPServerEdit) {
    this.#assert(context);
    if (!draft.isValid) throw new Error("invalid MCP server draft");
    const key = editorKey(draft.original?.id);
    const accept = () => {
      if (this.#snapshot.drafts.get(key) === draft) this.#removeDraft(key);
    };
    if (draft.original) {
      const request = draft.toUpdate();
      if (!request) {
        accept();
        this.#publish();
        return Promise.resolve(true);
      }
      return this.#start(
        context,
        key,
        new CommandBatch([
          {
            resource: key,
            execute: (context) => context.runtime.mcp.update(request),
            accept,
          },
        ]),
      );
    }
    const request = draft.toDraft();
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: `create:${request.name}`,
          execute: (context) => context.runtime.mcp.create(request),
          accept,
        },
      ]),
    );
  }
  #removeDraft(key: string) {
    if (!this.#snapshot.drafts.has(key)) return;
    const drafts = new Map(this.#snapshot.drafts);
    drafts.delete(key);
    this.#snapshot = { ...this.#snapshot, drafts };
  }
  remove(context: SettingsContext, target: MCPServerTarget) {
    const key = target.serverId;
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: key,
          execute: (context) => context.runtime.mcp.delete(target),
          accept: () => this.#removeDraft(key),
        },
      ]),
    );
  }
  setEnabled(
    context: SettingsContext,
    target: MCPServerTarget,
    enabled: boolean,
  ) {
    const key = target.serverId;
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: key,
          execute: (context) =>
            context.runtime.mcp.update({ ...target, enabled }),
        },
      ]),
    );
  }
  reconnect(context: SettingsContext, server: MCPServerTarget) {
    const key = server.serverId;
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: key,
          execute: (context) => context.runtime.mcp.reconnect(server),
        },
      ]),
    );
  }
  setExposure(context: SettingsContext, tool: MCPTool, enabled: boolean) {
    const { serverId, toolId, version } = tool.exposure;
    return this.#start(
      context,
      toolPolicyKey(serverId),
      new CommandBatch([
        {
          resource: serverId,
          execute: (context) =>
            context.runtime.mcp.setExposure({
              serverId,
              toolId,
              version,
              enabled,
            }),
        },
      ]),
    );
  }
  identity(server: string, name: string) {
    return this.#snapshot.identities.data?.find(
      (identity) =>
        identity.origin === "mcp" &&
        identity.serverId === server &&
        identity.name === name,
    );
  }
  setAutoApprove(
    context: SettingsContext,
    server: string,
    name: string,
    on: boolean,
  ) {
    const rules = this.#snapshot.rules;
    if (rules.phase !== "ready") return Promise.resolve(false);
    const identity = this.identity(server, name);
    if (!identity || this.#snapshot.identities.phase !== "ready")
      return Promise.resolve(false);
    const existing = this.#toolRule(identity);
    const resource = server;
    const step: CommandStep | undefined = on
      ? {
          resource,
          execute: (context) =>
            context.runtime.rules.put({
              rulesVersion: rules.data.version,
              ruleId: existing?.id,
              spec: {
                tool: identity,
                scope: "global",
                subject: { kind: "all" },
                decision: "allow",
              },
            }),
        }
      : existing?.decision === "allow"
        ? {
            resource,
            execute: (context) =>
              context.runtime.rules.remove({
                ruleId: existing.id,
                version: existing.version,
              }),
          }
        : undefined;
    if (!step) return Promise.resolve(true);
    return this.#start(
      context,
      toolPolicyKey(server),
      new CommandBatch([step]),
    );
  }

  #toolRule(identity: ToolID) {
    return this.#snapshot.rules.data?.items.find(
      (rule) =>
        rule.tool.origin === "mcp" &&
        identity.origin === "mcp" &&
        rule.tool.serverId === identity.serverId &&
        rule.tool.name === identity.name &&
        rule.tool.fingerprint === identity.fingerprint &&
        rule.tool.version === identity.version &&
        rule.scope === "global" &&
        rule.subject.kind === "all",
    );
  }

  autoApproveRule(server: string, name: string) {
    const identity = this.identity(server, name);
    const rule = identity && this.#toolRule(identity);
    return rule?.decision === "allow" ? rule : undefined;
  }
  authorize(context: SettingsContext, target: MCPServerTarget) {
    const key = target.serverId;
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: key,
          execute: (context) =>
            context.runtime.mcp.authorize(target, context.signal),
          accept: (context, value) => {
            const attempt = value as MCPAuthorization;
            this.#observeAttempt(context, key, attempt.id, context.signal);
          },
        },
      ]),
    );
  }

  #observeAttempt(
    context: SettingsContext,
    server: string,
    attemptId: string,
    signal: AbortSignal,
  ) {
    const authorization: AuthorizationObservation = {
      server,
      attemptId,
      read: { phase: "loading" },
    };
    this.#snapshot = {
      ...this.#snapshot,
      authorizations: new Map(this.#snapshot.authorizations).set(
        server,
        authorization,
      ),
    };
    this.#readAuthorization(context, authorization, signal);
  }
  async test(context: SettingsContext, key: string, draft: MCPServerEdit) {
    this.#assert(context);
    if (this.busy(key) || this.#snapshot.probing.has(key)) return;
    const controller = new AbortController();
    this.#snapshot = {
      ...this.#snapshot,
      probing: new Map(this.#snapshot.probing).set(key, controller),
    };
    this.#feedback(key);
    this.#publish();
    const signal = AbortSignal.any([
      context.signal,
      this.#source.signal,
      controller.signal,
    ]);
    try {
      const result = await context.track(() =>
        context.runtime.mcp.test(draft.toTest(), signal),
      );
      if (
        !signal.aborted &&
        (!this.#snapshot.drafts.has(key) ||
          this.#snapshot.drafts.get(key) === draft)
      )
        this.#feedback(key, { kind: "tested", outcome: result.state });
    } catch (error) {
      if (
        !signal.aborted &&
        (!this.#snapshot.drafts.has(key) ||
          this.#snapshot.drafts.get(key) === draft)
      )
        this.#feedback(key, { kind: "error", error });
    } finally {
      if (!this.#source.signal.aborted) {
        const probing = new Map(this.#snapshot.probing);
        probing.delete(key);
        this.#snapshot = { ...this.#snapshot, probing };
        this.#publish();
      }
    }
  }
  setImportText(context: SettingsContext, text: string) {
    this.#assert(context);
    if (this.#snapshot.commands.has(IMPORT)) return;
    this.#import = undefined;
    this.#snapshot = { ...this.#snapshot, importText: text };
    this.#feedback(IMPORT);
    this.#publish();
  }
  importServers(
    context: SettingsContext,
    choices: ReadonlyMap<string, LaunchSelection> = new Map(),
  ) {
    this.#assert(context);
    this.#import ??= new CommandBatch(
      parseMcpImport(this.#snapshot.importText)
        .map((entry) => entry.draft(choices.get(entry.name)))
        .map((input) => ({
          resource: `create:${input.name}`,
          execute: (context) => context.runtime.mcp.create(input),
        })),
    );
    return this.#start(context, IMPORT, this.#import);
  }
  busy(resource: string): boolean {
    return [...this.#snapshot.commands].some(
      ([key, { batch }]) =>
        key === resource ||
        batch.someRemainingResource((name) => name === resource),
    );
  }
  recover(context: SettingsContext, key: string) {
    this.#assert(context);
    const command = this.#snapshot.commands.get(key);
    if (command?.phase !== "unknown" || command.checking)
      return Promise.resolve(false);
    return this.#run(context, key, { ...command, checking: true });
  }
  #start(context: SettingsContext, key: string, batch: CommandBatch) {
    this.#assert(context);
    if (
      batch.complete ||
      this.busy(key) ||
      this.#snapshot.probing.has(key) ||
      batch.someRemainingResource(
        (resource) =>
          this.busy(resource) || this.#snapshot.probing.has(resource),
      )
    )
      return Promise.resolve(false);
    this.#feedback(key);
    return this.#run(context, key, { phase: "running", batch });
  }
  async #run(context: SettingsContext, key: string, command: ActiveCommand) {
    const { batch } = command;
    this.#command(key, command);
    while (!batch.complete) {
      let result: unknown;
      try {
        result = await batch.observe(context);
      } catch (error) {
        if (this.#snapshot.commands.get(key) !== command) return false;
        const observationCanceled =
          context.signal.aborted && error === context.signal.reason;
        if (
          batch.hasOriginal &&
          (mutationSettlementIsUnknown(error) || observationCanceled)
        ) {
          this.#command(key, { phase: "unknown", batch, error });
        } else {
          batch.releaseOriginal();
          if (!observationCanceled)
            this.#feedback(key, { kind: "error", error });
          this.#command(key);
          if (isErrorType(error, "version_conflict")) this.readServers(context);
        }
        return false;
      }
      if (this.#snapshot.commands.get(key) !== command) return false;
      batch.accept(context, result);
      if (!batch.complete) {
        command = { phase: "running", batch };
        this.#command(key, command);
      }
    }
    this.#command(key);
    if (!context.signal.aborted) this.refresh(context);
    return true;
  }
  retryAuthorization(context: SettingsContext, server: string) {
    this.#assert(context);
    const authorization = this.#snapshot.authorizations.get(server);
    if (authorization && shouldObserveAuthorization(authorization))
      this.#readAuthorization(context, authorization, context.signal);
  }
  #readAuthorization(
    context: SettingsContext,
    authorization: AuthorizationObservation,
    signal: AbortSignal,
  ) {
    const { attemptId, server } = authorization;
    const key = server;
    this.#read<MCPAuthDetail>(
      context,
      `authorization:${key}`,
      signal,
      authorization.read,
      async (signal) => {
        const detail = await context.runtime.mcp.authorization(
          { attemptId },
          signal,
        );
        if (
          detail.attempt.id !== attemptId ||
          detail.attempt.serverId !== server
        )
          throw new Error(
            "MCP authorization status belongs to another attempt",
          );
        return detail;
      },
      (read) => {
        if (this.#snapshot.authorizations.get(key)?.attemptId !== attemptId)
          return;
        const authorizations = new Map(this.#snapshot.authorizations);
        if (
          read.phase === "failed" &&
          isErrorType(read.error, "auth_expired")
        ) {
          authorizations.delete(key);
          this.#feedback(key, { kind: "error", error: read.error });
        } else {
          authorizations.set(key, { ...authorization, read });
        }
        this.#snapshot = { ...this.#snapshot, authorizations };
      },
    );
  }
  #read<T>(
    context: SettingsContext,
    key: string,
    parent: AbortSignal,
    previous: Read<T> | undefined,
    execute: (signal: AbortSignal) => Promise<T>,
    accept: (read: Read<T>) => void,
  ) {
    if (this.#source.signal.aborted || context.signal.aborted || parent.aborted)
      return;
    this.#assert(context);
    this.#reads.get(key)?.abort();
    const controller = new AbortController();
    this.#reads.set(key, controller);
    const signal = AbortSignal.any([
      parent,
      context.signal,
      this.#source.signal,
      controller.signal,
    ]);
    accept({ phase: "loading", data: previous?.data });
    this.#publish();
    void context.track(async () => {
      try {
        const data = await execute(signal);
        if (!signal.aborted) accept({ phase: "ready", data });
      } catch (error) {
        if (!signal.aborted)
          accept({ phase: "failed", data: previous?.data, error });
      } finally {
        if (this.#reads.get(key) === controller) this.#reads.delete(key);
        if (!signal.aborted) this.#publish();
      }
    });
  }
  #assert(context: SettingsContext) {
    this.#source.signal.throwIfAborted();
    context.signal.throwIfAborted();
    const component = context.component;
    if (
      context.runtimeIdentity !== this.#source.runtimeIdentity ||
      component.installationId !== this.#source.component.installationId ||
      component.release !== this.#source.component.release ||
      component.componentId !== this.#source.component.componentId
    )
      throw new Error("mcp settings belong to another installed source");
  }
  #command(key: string, value?: ActiveCommand) {
    const commands = new Map(this.#snapshot.commands);
    if (value) commands.set(key, value);
    else commands.delete(key);
    this.#snapshot = { ...this.#snapshot, commands };
    this.#publish();
  }
  #feedback(key: string, value?: Feedback) {
    const feedback = new Map(this.#snapshot.feedback);
    if (value) feedback.set(key, value);
    else feedback.delete(key);
    this.#snapshot = { ...this.#snapshot, feedback };
  }
  #publish() {
    this.#snapshot = {
      ...this.#snapshot,
      importProgress: this.#import?.progress,
    };
    for (const listener of this.#listeners) listener();
  }
}
