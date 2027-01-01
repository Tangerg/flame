import type {
  ComponentContext,
  ComponentResource,
  ReadFileRequest,
} from "@flame/runtime-client/wire";
import type { WireMethodName } from "@flame/runtime-client/methods";
import type { ComponentClient, FlameClient } from "./sdk";

function professional({ plugins, bindings }: FlameClient) {
  return {
    bindings: Object.freeze({ resolve: bindings.resolve, point: bindings.point }),
    plugins: Object.freeze({
      commands: plugins.commands,
      commandsVersion: plugins.commandsVersion,
      subscribeCommands: plugins.subscribeCommands,
      observeRecovery: plugins.observeRecovery,
      queryStream: plugins.queryStream,
      stream: plugins.stream,
      command: plugins.command,
      contract: plugins.contract,
      call: plugins.call,
      invoke: plugins.invoke,
      asset: plugins.asset,
      readLocale: plugins.readLocale,
    }),
  };
}

function observations(client: FlameClient) {
  return {
    runtime: Object.freeze({ describe: client.runtime.describe, watch: client.runtime.watch }),
    content: Object.freeze({ read: client.content.read }),
  };
}

function recordedItems(client: FlameClient) {
  return Object.freeze({ get: client.items.get, result: client.items.result });
}

function sessionRuntime(client: FlameClient) {
  const { sessions, items, runs, shells, history } = client;
  return Object.freeze({
    ...observations(client),
    ...professional(client),
    commands: Object.freeze({ get: client.commands.get }),
    sessions: Object.freeze({
      get: sessions.get,
      snapshot: sessions.snapshot,
      watch: sessions.watch,
      update: sessions.update,
      context: sessions.context,
      compact: sessions.compact,
    }),
    items: Object.freeze({ ...recordedItems(client), list: items.list }),
    runs: Object.freeze({ get: runs.get, list: runs.list }),
    history: Object.freeze({ export: history.export }),
    shells: Object.freeze({ list: shells.list, watch: shells.watch }),
    modelCalls: client.modelCalls,
    trajectory: client.trajectory,
    goals: client.goals,
    feedback: client.feedback,
  });
}

function workbenchRuntime(client: FlameClient) {
  const { runtime, host, plugins } = client;
  const { bindings, plugins: calls } = professional(client);
  return Object.freeze({
    bindings,
    plugins: Object.freeze({ ...calls, list: plugins.list }),
    runtime: Object.freeze({
      describe: runtime.describe,
      watch: runtime.watch,
      pendingCommands: runtime.pendingCommands,
      retryCommand: runtime.retryCommand,
    }),
    commands: Object.freeze({ get: client.commands.get }),
    host: Object.freeze({ executables: host.executables }),
    content: client.content,
    sessions: client.sessions,
    history: client.history,
    projects: client.projects,
    trajectory: client.trajectory,
    changes: client.changes,
    modelCalls: client.modelCalls,
    runs: Object.freeze({ get: client.runs.get, list: client.runs.list }),
    requests: client.requests,
    tools: client.tools,
    items: client.items,
    workspaces: client.workspaces,
    files: client.files,
    tasks: client.tasks,
    hooks: client.hooks,
    skills: client.skills,
    mcp: client.mcp,
    rules: client.rules,
    get maximumPageSize() {
      return client.maximumPageSize;
    },
    providers: client.providers,
    models: client.models,
    usage: client.usage,
    goals: client.goals,
    feedback: client.feedback,
  });
}

export type WorkbenchRuntime = ReturnType<typeof workbenchRuntime>;
export type SessionRuntime = ReturnType<typeof sessionRuntime>;
function workspaceServices(client: FlameClient, has: (...methods: WireMethodName[]) => boolean) {
  return {
    ...(has("changes.list", "changes.diff") && { changes: client.changes }),
    ...(has("files.read", "files.list", "files.paths", "files.search") && { files: client.files }),
    ...(has("workspaces.checkout", "workspaces.resolve", "workspaces.list") && {
      workspaces: client.workspaces,
    }),
    ...(has(
      "tasks.list",
      "tasks.create",
      "tasks.previewHandoff",
      "tasks.handoff",
      "tasks.release",
    ) && {
      tasks: client.tasks,
    }),
    ...(has("sessions.list", "sessions.create") && {
      sessions: Object.freeze({ list: client.sessions.list, create: client.sessions.create }),
    }),
  };
}

type WorkspaceService<Resource extends ComponentResource> = Resource extends "repositories"
  ? "workspaces"
  : Resource extends "taskSessions"
    ? "sessions"
    : Resource;
export type WorkspaceRuntime<Resources extends ComponentResource> = ReturnType<
  typeof observations
> &
  Pick<Readonly<Required<ReturnType<typeof workspaceServices>>>, WorkspaceService<Resources>>;
export type ToolResultRuntime = ReturnType<typeof observations> & {
  readonly items: ReturnType<typeof recordedItems>;
} & Partial<ReturnType<typeof professional>>;

/**
 * Project the authenticated Use. A package's requested resources are never
 * consulted here. A nested export receives the effective parent's capture.
 */
export function componentRuntime(client: ComponentClient, target: ComponentContext) {
  const has = (...methods: WireMethodName[]) =>
    methods.every((name) => client.componentMethods.includes(name));
  const calls = has("plugins.call", "plugins.stream", "plugins.contract")
    ? professional(client)
    : {};
  switch (target.scope) {
    case "client":
    case "installation":
      return { scope: target.scope, runtime: workbenchRuntime(client) } as const;
    case "file": {
      const { workspaceId, path, version } = target;
      if (!workspaceId || !path || !version || !has("files.read")) {
        throw new Error("Missing captured file grant");
      }
      const file = { workspaceId, path, version };
      return { scope: target.scope, file, runtime: fileComponentRuntime(client, file) } as const;
    }
    case "toolResult":
      return {
        scope: target.scope,
        runtime: Object.freeze({ ...observations(client), ...calls, items: recordedItems(client) }),
      } as const;
    case "session":
      return { scope: target.scope, runtime: sessionRuntime(client) } as const;
    case "workspace":
      return {
        scope: target.scope,
        runtime: Object.freeze({
          ...observations(client),
          ...calls,
          ...workspaceServices(client, has),
        }),
      } as const;
    default:
      return target satisfies never;
  }
}
export type ComponentAccess = ReturnType<typeof componentRuntime>;

/** The file and version captured when the host granted access. */
export interface FileSource {
  readonly workspaceId: string;
  readonly path: string;
  readonly version: string;
}

// Project each read variant separately so a focus still excludes a fixed range.
type FileReadOptions<Request> = {
  [Key in keyof Request as Exclude<Key, keyof FileSource>]: Request[Key];
};

export function fileComponentRuntime(client: FlameClient, source: FileSource) {
  const { workspaceId, path, version } = source;
  return Object.freeze({
    files: Object.freeze({
      read: (request: FileReadOptions<ReadFileRequest>, signal?: AbortSignal) =>
        client.files.read({ ...request, workspaceId, path, version }, signal),
    }),
    content: Object.freeze({ read: client.content.read }),
  });
}
export type FileComponentRuntime = ReturnType<typeof fileComponentRuntime>;
