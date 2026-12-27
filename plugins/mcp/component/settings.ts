import {
  mutationSettlementIsUnknown,
  isErrorType,
  type ComponentSource,
  observeRuntimeSnapshot,
} from "@flame/component-sdk";
import type {
  MCPServer,
  MCPAuthorization,
  MCPAuthDetail,
  MCPServerTarget,
  MCPStatus,
  Executable,
  Workspace,
} from "@flame/runtime-client/wire";
import type { MutationPromise } from "@flame/runtime-client";
import { MCPServerEdit } from "./draft";
import { parseMcpImport, type LaunchSelection } from "./import";
import { CommandBatch, type SettingsContext } from "./command";
import { directoryTarget } from "./model";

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
  | { kind: "tested"; status: MCPStatus }
  /** Only the saved server has the stored values that the test needs. */
  | { kind: "untested" };
export interface AuthorizationObservation {
  server: string;
  attemptId: string;
  read: Read<MCPAuthDetail>;
  /** It was under way while this view was open, which makes its outcome news. */
  isWatched: boolean;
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
  launch: Read<{ programs: Executable[]; workspaces: Workspace[] }>;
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
// What a draft, a command or its feedback is about.
export const ADD = "add";
export const IMPORT = "import";
export const serverKey = (name: string) => `server:${name}`;
export const serverName = (resource: string) =>
  resource.startsWith(serverKey(""))
    ? resource.slice(serverKey("").length)
    : undefined;
const initial = (): SettingsState => ({
  servers: { phase: "loading" },
  launch: { phase: "loading" },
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
    // What an earlier visit was told has been read.
    this.#snapshot = {
      ...this.#snapshot,
      feedback: new Map(),
      observationFailure: undefined,
    };
    this.#publish();
    const stop = observeRuntimeSnapshot(
      {
        runtime: context.runtime,
        signal: AbortSignal.any([context.signal, this.#source.signal]),
        track: context.track,
      },
      { topics: [{ name: "mcp" }] },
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
    for (const authorization of this.#snapshot.authorizations.values())
      if (shouldObserveAuthorization(authorization))
        this.#readAuthorization(context, authorization, signal);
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
          this.#rebaseDrafts(servers.data);
          for (const server of servers.data) {
            const id = server.currentAttemptId;
            if (
              id &&
              id !== this.#snapshot.authorizations.get(server.name)?.attemptId
            ) {
              this.#observeAttempt(context, server.name, id, false, signal);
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
  /** An edit goes on from what its server has become. */
  #rebaseDrafts(servers: readonly MCPServer[]) {
    const drafts = new Map(this.#snapshot.drafts);
    for (const [key, draft] of drafts) {
      const latest = servers.find(({ name }) => name === draft.original?.name);
      if (latest && latest.version !== draft.original?.version)
        drafts.set(key, draft.onto(latest));
    }
    this.#snapshot = { ...this.#snapshot, drafts };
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
  dismissFeedback(key: string) {
    if (!this.#snapshot.feedback.has(key)) return;
    this.#feedback(key);
    this.#publish();
  }
  save(context: SettingsContext, draft: MCPServerEdit) {
    this.#assert(context);
    if (!draft.isValid) throw new Error("invalid MCP server draft");
    const key = draft.original ? serverKey(draft.original.name) : ADD;
    const accept = (_: SettingsContext, server: unknown) => {
      this.#removeDraft(key);
      this.#adoptServer(server as MCPServer, draft.original?.version);
    };
    if (draft.original) {
      const request = draft.toUpdate();
      if (!request) {
        this.#removeDraft(key);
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
    const key = serverKey(target.server);
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: key,
          execute: (context) => context.runtime.mcp.delete(target),
          accept: () => {
            this.#removeDraft(key);
            this.#updateServers((servers) =>
              servers.filter(
                ({ name, version }) =>
                  name !== target.server || version !== target.version,
              ),
            );
          },
        },
      ]),
    );
  }
  // An answer stands until the next read. It replaces only the version its command
  // was sent for, because a read may have seen more by the time it arrives.
  #adoptServer(server: MCPServer, from?: string) {
    this.#updateServers((servers) =>
      servers.some(({ name }) => name === server.name)
        ? servers.map((other) =>
            other.name === server.name && other.version === from
              ? server
              : other,
          )
        : [...servers, server],
    );
  }
  #updateServers(change: (servers: MCPServer[]) => MCPServer[]) {
    const { servers } = this.#snapshot;
    if (servers.data)
      this.#snapshot = {
        ...this.#snapshot,
        servers: { ...servers, data: change(servers.data) },
      };
  }
  /** Sends a command on a server after the one under way, for what that one left. */
  async #onServer(
    context: SettingsContext,
    target: MCPServerTarget,
    execute: (
      context: SettingsContext,
      target: MCPServerTarget,
    ) => MutationPromise<unknown>,
    accept: (context: SettingsContext, value: unknown, from: string) => void,
  ) {
    const key = serverKey(target.server);
    while (this.#snapshot.commands.get(key)?.phase === "running") {
      await this.#nextChange(context.signal);
      if (context.signal.aborted) return false;
    }
    const latest = this.#snapshot.servers.data?.find(
      ({ name }) => name === target.server,
    );
    const current = latest ? directoryTarget(latest) : target;
    return this.#start(
      context,
      key,
      new CommandBatch([
        {
          resource: key,
          execute: (context) => execute(context, current),
          accept: (context, value) => accept(context, value, current.version),
        },
      ]),
    );
  }
  #nextChange(signal: AbortSignal) {
    return new Promise<void>((resolve) => {
      const settle = () => {
        stop();
        signal.removeEventListener("abort", settle);
        resolve();
      };
      const stop = this.subscribe(settle);
      signal.addEventListener("abort", settle);
    });
  }
  setEnabled(
    context: SettingsContext,
    target: MCPServerTarget,
    enabled: boolean,
  ) {
    return this.#onServer(
      context,
      target,
      ({ runtime }, target) => runtime.mcp.update({ ...target, enabled }),
      (_, server, from) => this.#adoptServer(server as MCPServer, from),
    );
  }
  reconnect(context: SettingsContext, target: MCPServerTarget) {
    return this.#onServer(
      context,
      target,
      ({ runtime }, target) => runtime.mcp.reconnect(target),
      (_, server, from) => this.#adoptServer(server as MCPServer, from),
    );
  }
  authorize(context: SettingsContext, target: MCPServerTarget) {
    return this.#onServer(
      context,
      target,
      ({ runtime, signal }, target) => runtime.mcp.authorize(target, signal),
      (context, value) => {
        const { id } = value as MCPAuthorization;
        this.#observeAttempt(context, target.server, id, true, context.signal);
      },
    );
  }

  #observeAttempt(
    context: SettingsContext,
    server: string,
    attemptId: string,
    isWatched: boolean,
    signal: AbortSignal,
  ) {
    const authorization: AuthorizationObservation = {
      server,
      attemptId,
      read: { phase: "loading" },
      isWatched,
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
    const request = draft.toTest();
    if (!request) {
      this.#feedback(key, { kind: "untested" });
      this.#publish();
      return;
    }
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
      const status = await context.track(() =>
        context.runtime.mcp.test(request, signal),
      );
      if (!signal.aborted) this.#feedback(key, { kind: "tested", status });
    } catch (error) {
      if (!signal.aborted) this.#feedback(key, { kind: "error", error });
    } finally {
      if (!this.#source.signal.aborted) {
        const probing = new Map(this.#snapshot.probing);
        probing.delete(key);
        this.#snapshot = { ...this.#snapshot, probing };
        this.#publish();
      }
    }
  }
  /** An import that stopped halfway goes on with its text. */
  beginImport(context: SettingsContext) {
    const { importProgress } = this.#snapshot;
    if (importProgress?.completed === importProgress?.total)
      this.setImportText(context, "");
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
  /** Its last command got no answer, which holds back the next one. */
  unanswered(server: string): boolean {
    return this.#snapshot.commands.get(serverKey(server))?.phase === "unknown";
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
          // What was refused may have changed since it was read.
          if (!context.signal.aborted) this.refresh(context);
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
    this.#read<MCPAuthDetail>(
      context,
      `authorization:${server}`,
      signal,
      authorization.read,
      async (signal) => {
        const detail = await context.runtime.mcp.authorization(
          { attemptId },
          signal,
        );
        if (detail.attempt.id !== attemptId || detail.attempt.server !== server)
          throw new Error(
            "MCP authorization status belongs to another attempt",
          );
        return detail;
      },
      (read) => {
        if (this.#snapshot.authorizations.get(server)?.attemptId !== attemptId)
          return;
        const authorizations = new Map(this.#snapshot.authorizations);
        if (
          read.phase === "failed" &&
          isErrorType(read.error, "auth_expired")
        ) {
          authorizations.delete(server);
          this.#feedback(serverKey(server), {
            kind: "error",
            error: read.error,
          });
        } else {
          const isUnderWay = read.data && !read.data.attempt.finishedAt;
          authorizations.set(server, {
            ...authorization,
            read,
            isWatched: authorization.isWatched || isUnderWay === true,
          });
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
