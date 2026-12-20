import {
  mutationSettlementIsUnknown,
  isErrorType,
  type ComponentSource,
  observeRuntimeSnapshot,
} from "@flame/component-sdk";
import type {
  RuleSet,
  MCPAuthorizationAttempt,
  MCPAuthorizationAttemptRef,
  MCPDirectoryTarget,
  MCPServerID,
  MCPTool,
  MCPTestResult,
} from "@flame/runtime-client/wire";
import {
  candidate,
  sameMCPServer,
  serverKey,
  serverSettings,
  userMCPServer,
  type MCPServerSettings,
} from "./model";
import { MCPServerEdit } from "./draft";
import { parseMcpImport } from "./import";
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
  | { readonly phase: "unknown"; readonly error: unknown };
type ActiveCommand = Command & { readonly batch: CommandBatch };
export type Feedback =
  | { kind: "error"; error: unknown }
  | { kind: "tested"; outcome: MCPTestResult["outcome"] };
interface AuthorizationObservation {
  server: MCPServerID;
  reference: MCPAuthorizationAttemptRef;
  read: Read<MCPAuthorizationAttempt>;
}

export function shouldObserveAuthorization(
  observation: AuthorizationObservation,
): boolean {
  return (
    observation.read.data === undefined ||
    observation.read.data.status.type === "pending"
  );
}

interface Snapshot {
  servers: Read<MCPServerSettings[]>;
  tools: ReadonlyMap<string, Read<MCPTool[]>>;
  exposure: ReadonlyMap<string, Read<string[]>>;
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
export const editorKey = (server?: MCPServerID) =>
  server ? serverKey(server) : ADD;
export const toolPolicyKey = (server: MCPServerID) =>
  `tools:${serverKey(server)}`;
const initial = (): SettingsState => ({
  servers: { phase: "loading" },
  tools: new Map(),
  exposure: new Map(),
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
    return observeRuntimeSnapshot(
      {
        runtime: context.runtime,
        signal: AbortSignal.any([context.signal, this.#source.signal]),
        track: context.track,
      },
      { topics: ["mcp.changed", "plugins.changed", "approvals.changed"] },
      (signal) => this.refresh(context, signal),
      (error) => {
        this.#snapshot = { ...this.#snapshot, observationFailure: { error } };
        this.#publish();
      },
    );
  }
  refresh(context: SettingsContext, signal = context.signal) {
    this.readServers(context, signal);
    this.readRules(context, signal);
    for (const authorization of this.#snapshot.authorizations.values())
      if (shouldObserveAuthorization(authorization))
        this.#readAuthorization(context, authorization, signal);
    const servers = this.#snapshot.servers.data;
    for (const server of servers ?? [])
      if (this.#snapshot.tools.has(serverKey(server.id)))
        this.readTools(context, server.id, signal);
  }
  readServers(context: SettingsContext, signal = context.signal) {
    this.#read(
      context,
      "servers",
      signal,
      this.#snapshot.servers,
      async (signal) =>
        (await context.runtime.mcp.list(signal)).items.map(serverSettings),
      (servers) => {
        this.#snapshot = { ...this.#snapshot, servers };
      },
    );
  }
  readRules(context: SettingsContext, signal = context.signal) {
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
  readTools(
    context: SettingsContext,
    server: MCPServerID,
    signal = context.signal,
  ) {
    const key = serverKey(server);
    this.#read(
      context,
      `tools:${key}`,
      signal,
      this.#snapshot.tools.get(key),
      async (signal) =>
        (await context.runtime.mcp.listTools(server, signal)).items,
      (read) => {
        this.#snapshot = {
          ...this.#snapshot,
          tools: new Map(this.#snapshot.tools).set(key, read),
        };
      },
    );
    this.#read(
      context,
      `exposure:${key}`,
      signal,
      this.#snapshot.exposure.get(key),
      async (signal) =>
        (await context.runtime.mcp.toolExposure(server, signal)).disabledTools,
      (read) => {
        this.#snapshot = {
          ...this.#snapshot,
          exposure: new Map(this.#snapshot.exposure).set(key, read),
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
    const request = candidate(draft.toInput());
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: serverKey(userMCPServer(request.name)),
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
  remove(context: SettingsContext, target: MCPDirectoryTarget) {
    const key = serverKey(target.server);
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
    target: MCPDirectoryTarget,
    enabled: boolean,
  ) {
    const key = serverKey(target.server);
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
  reconnect(context: SettingsContext, server: MCPServerID) {
    const key = serverKey(server);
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
  setExposure(
    context: SettingsContext,
    server: MCPServerID,
    name: string,
    disabled: boolean,
  ) {
    return this.#start(
      context,
      toolPolicyKey(server),
      new CommandBatch([
        {
          resource: serverKey(server),
          execute: (context) =>
            context.runtime.mcp.setToolExposure({ server, name, disabled }),
        },
      ]),
    );
  }
  setAutoApprove(
    context: SettingsContext,
    server: MCPServerID,
    name: string,
    on: boolean,
  ) {
    const rules = this.#snapshot.rules;
    if (rules.phase !== "ready") return Promise.resolve(false);
    const tool = this.#snapshot.tools
      .get(serverKey(server))
      ?.data?.find((tool) => tool.name === name);
    if (!tool) return Promise.resolve(false);
    const existing = this.#toolRule(tool);
    const resource = serverKey(server);
    const step: CommandStep | undefined = on
      ? {
          resource,
          execute: (context) =>
            context.runtime.rules.put({
              rulesVersion: rules.data.version,
              ruleId: existing?.id,
              spec: {
                tool: tool.identity,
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

  #toolRule(tool: MCPTool) {
    const identity = tool.identity;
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

  autoApproveRule(server: MCPServerID, name: string) {
    const tool = this.#snapshot.tools
      .get(serverKey(server))
      ?.data?.find((tool) => tool.name === name);
    const rule = tool && this.#toolRule(tool);
    return rule?.decision === "allow" ? rule : undefined;
  }
  authorize(context: SettingsContext, server: MCPServerID) {
    const key = serverKey(server);
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: key,
          execute: (context) =>
            context.runtime.mcp.authorizationAttempts.create(
              server,
              context.signal,
            ),
          accept: (_, value) => {
            const reference = value as MCPAuthorizationAttemptRef;
            const authorization: AuthorizationObservation = {
              server,
              reference,
              read: { phase: "loading" },
            };
            this.#snapshot = {
              ...this.#snapshot,
              authorizations: new Map(this.#snapshot.authorizations).set(
                key,
                authorization,
              ),
            };
          },
        },
      ]),
    );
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
        context.runtime.mcp.test(candidate(draft.toInput()), signal),
      );
      if (
        !signal.aborted &&
        (!this.#snapshot.drafts.has(key) ||
          this.#snapshot.drafts.get(key) === draft)
      )
        this.#feedback(key, { kind: "tested", outcome: result.outcome });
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
  importServers(context: SettingsContext) {
    this.#assert(context);
    this.#import ??= new CommandBatch(
      parseMcpImport(this.#snapshot.importText).map((input) => ({
        resource: serverKey(userMCPServer(input.name)),
        execute: (context) => context.runtime.mcp.create(candidate(input)),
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
    if (command?.phase !== "unknown") return Promise.resolve(false);
    return this.#run(context, key, command.batch);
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
    return this.#run(context, key, batch);
  }
  async #run(context: SettingsContext, key: string, batch: CommandBatch) {
    const running: ActiveCommand = { phase: "running", batch };
    this.#command(key, running);
    while (!batch.complete) {
      let result: unknown;
      try {
        result = await batch.observe(context);
      } catch (error) {
        if (this.#snapshot.commands.get(key) !== running) return false;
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
      if (this.#snapshot.commands.get(key) !== running) return false;
      batch.accept(context, result);
      if (!batch.complete) this.#publish();
    }
    this.#command(key);
    if (!context.signal.aborted) this.refresh(context);
    return true;
  }
  retryAuthorization(context: SettingsContext, server: MCPServerID) {
    this.#assert(context);
    const authorization = this.#snapshot.authorizations.get(serverKey(server));
    if (authorization && shouldObserveAuthorization(authorization))
      this.#readAuthorization(context, authorization, context.signal);
  }
  #readAuthorization(
    context: SettingsContext,
    authorization: AuthorizationObservation,
    signal: AbortSignal,
  ) {
    const { reference, server } = authorization;
    const key = serverKey(server);
    this.#read<MCPAuthorizationAttempt>(
      context,
      `authorization:${key}`,
      signal,
      authorization.read,
      async (signal) => {
        const attempt = await context.runtime.mcp.authorizationAttempts.get(
          reference.attemptId,
          signal,
        );
        if (
          attempt.id !== reference.attemptId ||
          !sameMCPServer(attempt.server, server)
        )
          throw new Error(
            "MCP authorization status belongs to another attempt",
          );
        return attempt;
      },
      (read) => {
        if (this.#snapshot.authorizations.get(key)?.reference !== reference)
          return;
        const authorizations = new Map(this.#snapshot.authorizations);
        if (
          read.phase === "failed" &&
          isErrorType(read.error, "mcp_authorization_attempt_not_found")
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
      context.runtime !== this.#source.runtimeIdentity ||
      component.installationId !== this.#source.component.installationId ||
      component.digest !== this.#source.component.digest ||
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
