import { releaseID, type InstalledPackage } from "@/features/plugins/adapters/packages";
import { spawn } from "node:child_process";
import { appendFile, mkdir, writeFile, copyFile, cp, link, readFile } from "node:fs/promises";
import { createConnection } from "node:net";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { afterAll, beforeAll, expect, inject } from "vitest";
import {
  createFlameClient,
  connectComponentClient,
  type BrowserUse,
  createHttpTransport,
  JSONRPC_VERSION,
  type SessionId,
  type MutationJournalStorage,
  type DeleteSessionRequest,
} from "@flame/runtime-client";
import { isWireStreamingMethodName, type WireMethodName } from "@flame/runtime-client/methods";
import {
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  PROTOCOL_VERSION,
  RPC_HTTP,
  type DiscoverResponse,
  type MCPTool,
  type PluginInstallation,
} from "@flame/runtime-client/wire";
import { fileURLToPath } from "node:url";
import { removeFixtureDirectory } from "./fixtureDirectory";
import {
  startFakeProvider,
  type FakeProvider,
  type ModelCatalogFault,
  type ProviderGate,
} from "./fakeProvider";
import {
  defaultTestDeadlineMilliseconds,
  processStartupMilliseconds,
  waitUntilReady,
  within,
} from "./observation";
import { authorTestPackage } from "./transfer";

const mcpFixtureSource = fileURLToPath(new URL("./mcp-ping.mjs", import.meta.url));

export const managedSkillName = "runtime-http-e2e";

const managedPackageTools = [
  ["memory", "search"],
  ["schedules", "list"],
] as const;
type ManagedPackage = (typeof managedPackageTools)[number][0];

const runtimeFixtureStartupMilliseconds = 60_000;
const runtimeFixtureGracefulShutdownMilliseconds = 10_000;

function observeProcess(child: ReturnType<typeof spawn>) {
  const exited = new Promise<{ code: number | null; signal: NodeJS.Signals | null }>(
    (resolve, reject) => {
      child.once("error", reject);
      child.once("close", (code, signal) => resolve({ code, signal }));
    },
  );
  return { child, exited };
}

function signalProcess(owner: ReturnType<typeof observeProcess>, signal: NodeJS.Signals) {
  const { child } = owner;
  if (
    child.exitCode === null &&
    child.signalCode === null &&
    (signal === "SIGKILL" || !child.killed)
  ) {
    if (!child.kill(signal)) throw new Error(`failed to send ${signal} to process ${child.pid}`);
  }
  return owner.exited;
}

const runtimeListen = "127.0.0.1:0";
const listenerAnnouncement = "[flame] http listening on ";
const sandboxExecutable = "/usr/bin/sandbox-exec";
const worktreeWriterName = "flame-worktree-writer";
const unavailableIsolationProfile = `(version 1)(allow default)(deny file-read-metadata (literal "${sandboxExecutable}"))`;

async function openRuntimeConnection(baseUrl: string, localToken: string) {
  let discovery: DiscoverResponse | undefined;
  const connect = (fetch?: typeof globalThis.fetch, browser?: BrowserUse) =>
    createFlameClient(
      createHttpTransport({
        baseUrl,
        fetch,
        localToken,
        browser,
        expectedScope: discovery?.scope,
      }),
      {
        capabilities: () => discovery,
      },
    );
  const client = connect();
  try {
    discovery = await client.runtime.describe();
    const { id: workspaceId } = await client.workspaces.resolve({ kind: "default" });
    return { baseUrl, localToken, client, discovery, connect, workspaceId };
  } catch (cause) {
    await client.close();
    throw cause;
  }
}

export function rpcCommandKey(body: BodyInit | null | undefined): string | null {
  const { params } = JSON.parse(String(body)) as { params: { _command?: { key: string } } };
  return params._command?.key ?? null;
}

export function useRuntimeFixture(
  suite: string,
  {
    packages,
    isolationUnavailable: defaultIsolationUnavailable = false,
    instructions,
    modelCatalogFault,
  }: {
    packages: readonly string[] | "all";
    instructions?: string;
    isolationUnavailable?: boolean;
    modelCatalogFault?: () => Promise<ModelCatalogFault | undefined>;
  },
) {
  const environmentRoot = inject("runtimeHttpEnvironmentRoot");
  // Each suite owns a fresh Runtime, so its workspace and durable state start
  // empty; they stay out of the shared distribution beside the executables.
  const suiteRoot = join(environmentRoot, "suites", suite);
  const root = join(suiteRoot, "workspace");
  const runtimeHome = join(suiteRoot, "home");
  const runtimeData = join(suiteRoot, "runtime-data");
  const runtimeStore = join(runtimeData, "runtime");
  const localTokenPath = join(suiteRoot, "runtime-token");
  const shippedPluginsDirectory = join(environmentRoot, "plugins");
  const distribution = packages === "all" ? environmentRoot : join(suiteRoot, "distribution");
  const mcpFixturePath = join(suiteRoot, "mcp-fixture.mjs");
  let providerBaseUrl = "";
  let runtime: ReturnType<typeof observeProcess> | undefined;
  let processRunner: ReturnType<typeof observeProcess> | undefined;
  let runnerOutput = "";
  let provider: FakeProvider | undefined;
  let providerGate: ProviderGate | undefined;
  let connection: Awaited<ReturnType<typeof openRuntimeConnection>> | undefined;
  let processOutput = "";
  const runtimeExecutable = join(distribution, "flame-e2e");
  const worktreeWriterExecutable = join(distribution, worktreeWriterName);
  const cliExecutable = join(environmentRoot, "flame-cli-e2e");
  const initialManagedInstallations = new Map<ManagedPackage, InstalledPackage>();
  const managedPackages = managedPackageTools.filter(
    ([name]) => packages === "all" || packages.includes(name),
  );

  const current = () => {
    if (!connection) throw new Error("runtime client was not initialized");
    return connection;
  };

  const withRelease = async (installation: PluginInstallation): Promise<InstalledPackage> => ({
    ...installation,
    release: await current().client.plugins.release(releaseID(installation)),
  });
  const getInstallation = async (installationId: string) => {
    const { items } = await current().client.plugins.list({ installationId });
    if (items.length !== 1 || items[0]!.id !== installationId)
      throw new Error(`installation ${installationId} is unavailable`);
    return withRelease(items[0]!);
  };
  const packageNamed = async (name: string) => {
    const rows = await current().client.plugins.list().autoPagingToArray();
    const found = rows.filter((row) => row.selected.name === name);
    if (found.length !== 1)
      throw new Error(`expected one distribution package ${name}, got ${found.length}`);
    return withRelease(found[0]!);
  };

  const initialManagedInstallation = (feature: ManagedPackage) => {
    const installation = initialManagedInstallations.get(feature);
    if (!installation) throw new Error(`this fixture did not capture flame.${feature} at startup`);
    return installation;
  };

  const installationServer = async (installationId: string, name: string) => {
    const servers = await current()
      .client.mcp.servers({ origin: "installation" })
      .autoPagingToArray();
    const server = servers.find(
      (server) => server.release?.installationId === installationId && server.name === name,
    );
    if (!server) throw new Error(`Missing server ${name} for installation ${installationId}`);
    return server.id;
  };
  const awaitMCPTools = async (
    server: string,
    ready: (tools: MCPTool[]) => boolean,
    readyBefore = Date.now() + processStartupMilliseconds,
  ) => {
    const runtime = current().client;
    const controller = new AbortController();
    const deadline = AbortSignal.timeout(Math.max(0, readyBefore - Date.now()));
    const signal = AbortSignal.any([controller.signal, deadline]);
    let tools: MCPTool[] = [];
    const read = async () => {
      tools = await runtime.mcp.tools({ serverId: server }, signal).autoPagingToArray();
      return ready(tools);
    };
    try {
      const subscription = await runtime.runtime.watch({ topics: [{ name: "mcp" }] }, signal);
      if (await read()) return tools;
      for await (const event of subscription.events) {
        const ref = event.invalidate?.ref;
        if (ref?.type === "Server" && ref.id !== server) continue;
        if (await read()) return tools;
      }
      throw new Error("MCP tool subscription ended before discovery completed");
    } catch (cause) {
      throw new Error(
        `MCP discovery for ${JSON.stringify(server)} ended with tools ${JSON.stringify(tools.map(({ name }) => name))}. ${processOutput}`,
        { cause },
      );
    } finally {
      controller.abort();
    }
  };

  const runtimeEnvironment = () => ({
    ...process.env,
    HOME: runtimeHome,
    FLAME_HOME: runtimeData,
    FLAME_PROVIDER: "openai-compatible",
    FLAME_MODEL: "e2e-model",
    FLAME_APIKEY: "e2e-placeholder-key",
    FLAME_BASEURL: providerBaseUrl,
    OPENAI_COMPATIBLE_API_KEY: "e2e-placeholder-key",
    OPENAI_API_KEY: "",
    FLAME_SERVER_LISTEN: runtimeListen,
    FLAME_SERVER_LOCALTOKENPATH: localTokenPath,
    OTEL_SDK_DISABLED: "true",
  });

  const startRunnerProcess = async (readyBefore = Date.now() + processStartupMilliseconds) => {
    const directory = join(runtimeStore, "runner");
    const socketPath = join(directory, "control.sock");
    const child = spawn(
      join(distribution, "frame-runner"),
      ["--directory", directory, "--socket", socketPath],
      { cwd: root, stdio: ["ignore", "pipe", "pipe"] },
    );
    child.stdout.on("data", (chunk: Buffer) => {
      runnerOutput += chunk.toString();
    });
    child.stderr.on("data", (chunk: Buffer) => {
      runnerOutput += chunk.toString();
    });
    processRunner = observeProcess(child);
    const { exited } = processRunner;
    const stopped = exited.then(({ code, signal }) => {
      throw new Error(
        `runner exited before fixture shutdown (${code}, ${signal}): ${runnerOutput}`,
      );
    });
    // The fixture owns this process across deliberate Host crashes. This probe
    // only orders startup; Runtime still performs the original identity handshake.
    while (Date.now() < readyBefore) {
      const socket = createConnection(socketPath);
      try {
        await within(
          Promise.race([
            new Promise<void>((resolve, reject) => {
              socket.once("connect", resolve);
              socket.once("error", reject);
            }),
            stopped,
          ]),
          "runner control listener",
          readyBefore - Date.now(),
        );
        return;
      } catch (error) {
        const code = (error as NodeJS.ErrnoException).code;
        if (code !== "ENOENT" && code !== "ECONNREFUSED") throw error;
      } finally {
        socket.destroy();
      }
      await new Promise((resolve) => setTimeout(resolve, 25));
    }
    throw new Error(`timed out waiting for runner control listener: ${runnerOutput}`);
  };

  const stopRunnerProcess = async () => {
    const owner = processRunner;
    if (!owner) return;
    if (owner.child.exitCode !== null || owner.child.signalCode !== null)
      throw new Error(`runner exited before fixture shutdown: ${runnerOutput}`);
    const result = await signalProcess(owner, "SIGTERM");
    if (result.code !== 0 || result.signal !== null)
      throw new Error(
        `original runner shutdown failed (${result.code}, ${result.signal}): ${runnerOutput}`,
      );
    processRunner = undefined;
  };

  const closeClient = () => {
    const previous = connection;
    connection = undefined;
    return previous?.client.close();
  };

  const startRuntimeProcess = async ({
    readyBefore = Date.now() + processStartupMilliseconds,
    isolationUnavailable = defaultIsolationUnavailable,
    executableSearchPath = process.env.PATH,
  } = {}) => {
    const previous = connection?.discovery;
    await closeClient();
    processOutput = "";
    const restricted = isolationUnavailable && process.platform === "darwin";
    const executable = restricted ? sandboxExecutable : runtimeExecutable;
    const args = restricted ? ["-p", unavailableIsolationProfile, runtimeExecutable] : [];
    const child = spawn(executable, args, {
      cwd: root,
      env: { ...runtimeEnvironment(), PATH: executableSearchPath },
      stdio: ["ignore", "pipe", "pipe"],
    });
    const owner = observeProcess(child);
    runtime = owner;
    const listener = Promise.withResolvers<string>();
    child.stdout.on("data", (chunk: Buffer) => {
      processOutput += chunk.toString();
    });
    createInterface({ input: child.stderr }).on("line", (line) => {
      processOutput += `${line}\n`;
      if (line.startsWith(listenerAnnouncement))
        listener.resolve(line.slice(listenerAnnouncement.length));
    });
    const stopped = owner.exited.then(({ code, signal }) => {
      throw new Error(`Runtime exited before readiness (${code}, ${signal}): ${processOutput}`);
    });
    const address = await within(
      Promise.race([listener.promise, stopped]),
      "Runtime's bound address",
      readyBefore - Date.now(),
    );
    const url = new URL(`http://${address}`);
    if (url.port === "0") throw new Error(`Runtime advertised the unbound listener ${address}`);
    await Promise.race([waitUntilReady(url.origin, () => processOutput, readyBefore), stopped]);
    const token = await readFile(localTokenPath, "utf8");
    connection = await openRuntimeConnection(url.origin, token);
    if (previous) {
      const description = connection.discovery;
      expect(description.instanceId).not.toBe(previous.instanceId);
      expect(description.scope).toBe(previous.scope);
    }
    if (managedPackages.length && initialManagedInstallations.size === 0) {
      for (const [feature] of managedPackages) {
        const name = `flame.${feature}`;
        const installation = await packageNamed(name);
        if (!installation?.enabled) throw new Error(`the distribution did not enable ${name}`);
        expect(installation.release.diagnostics).toEqual([]);
        initialManagedInstallations.set(feature, installation);
      }
    }
    for (const [feature, toolName] of managedPackages) {
      const installation = initialManagedInstallation(feature);
      await awaitMCPTools(
        await installationServer(installation.id, feature),
        (tools) => tools.some(({ name }) => name === toolName),
        readyBefore,
      );
    }
  };

  const stopRuntimeProcess = async () => {
    if (!runtime) return;
    const { code, signal } = await signalProcess(runtime, "SIGTERM");
    if (code !== 0 || signal !== null)
      throw new Error(`Runtime shutdown failed (${code}, ${signal}): ${processOutput}`);
  };

  const killRuntimeProcess = async () => {
    if (runtime) await within(signalProcess(runtime, "SIGKILL"), "Runtime SIGKILL exit");
  };

  const postRPCDocument = (
    body: string,
    headers: Record<string, string> = {},
  ): Promise<Response> => {
    const endpoint = HTTP_ENDPOINTS.rpc;
    return fetch(new URL(endpoint.path, current().baseUrl), {
      method: endpoint.method,
      headers: {
        Authorization: "Bearer " + current().localToken,
        Accept: RPC_HTTP.documentMediaType,
        [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
        [HTTP_HEADERS.scope]: current().discovery.scope,
        [HTTP_HEADERS.contentType]: RPC_HTTP.documentMediaType,
        ...headers,
      },
      body,
    });
  };

  const postRPC = (
    method: WireMethodName,
    params: unknown,
    options: Record<string, string> = {},
  ) => {
    const { commandKey, ...headers } = options;
    const fields =
      commandKey === undefined ? params : { ...(params as object), _command: { key: commandKey } };
    return postRPCDocument(
      JSON.stringify({ jsonrpc: JSONRPC_VERSION, id: method, method, params: fields }),
      {
        Accept: isWireStreamingMethodName(method)
          ? [RPC_HTTP.streamMediaType, RPC_HTTP.documentMediaType].join(", ")
          : RPC_HTTP.documentMediaType,
        ...headers,
      },
    );
  };

  const startCLI = (args: string[], home = join(suiteRoot, "cli-data")) => {
    const child = spawn(cliExecutable, ["--runtime-url", current().baseUrl, ...args], {
      cwd: root,
      env: {
        ...process.env,
        FLAME_HOME: home,
        XDG_CONFIG_HOME: join(suiteRoot, "cli-config"),
        FLAME_RUNTIME_TOKEN: current().localToken,
        FLAME_PROVIDER: "",
        FLAME_MODEL: "",
        FLAME_APIKEY: "",
        FLAME_BASEURL: "",
        OTEL_SDK_DISABLED: "true",
      },
      stdio: ["ignore", "pipe", "pipe"],
    });
    let stdout = "";
    let stderr = "";
    child.stdout.on("data", (chunk: Buffer) => {
      stdout += chunk.toString();
    });
    child.stderr.on("data", (chunk: Buffer) => {
      stderr += chunk.toString();
    });
    const done = new Promise<{ code: number | null; stdout: string; stderr: string }>((resolve) => {
      child.once("error", (error) => resolve({ code: null, stdout, stderr: error.message }));
      child.once("close", (code) => resolve({ code, stdout, stderr }));
    });
    return { child, done, home };
  };

  beforeAll(async () => {
    const readyBefore = Date.now() + runtimeFixtureStartupMilliseconds;
    await Promise.all([mkdir(root, { recursive: true }), mkdir(runtimeHome, { recursive: true })]);
    if (packages !== "all") {
      const directory = join(distribution, "plugins");
      const names = new Set(
        await Promise.all(
          packages.map(
            async (name) =>
              (
                JSON.parse(
                  await readFile(join(shippedPluginsDirectory, name, "plugin.json"), "utf8"),
                ) as { name: string }
              ).name,
          ),
        ),
      );
      const preset = JSON.parse(
        await readFile(join(shippedPluginsDirectory, "preset.json"), "utf8"),
      ) as {
        packages: Record<string, boolean>;
        providers: { package: string; contribution: string }[];
        instructions?: string;
      };
      await mkdir(directory, { recursive: true });
      await writeFile(
        join(directory, "preset.json"),
        JSON.stringify({
          ...preset,
          packages: Object.fromEntries(packages.map((name) => [name, preset.packages[name]])),
          providers: preset.providers.filter((provider) => names.has(provider.package)),
          instructions: instructions ?? preset.instructions,
        }),
      );
      await Promise.all([
        ...["flame-e2e", "frame-runner", worktreeWriterName].map((name) =>
          link(join(environmentRoot, name), join(distribution, name)),
        ),
        ...packages.map((name) =>
          cp(join(shippedPluginsDirectory, name), join(directory, name), { recursive: true }),
        ),
      ]);
    }
    if (packages === "all" || packages.includes("mcp")) {
      await copyFile(mcpFixtureSource, mcpFixturePath);
      await mkdir(runtimeStore, { recursive: true });
      await writeFile(
        join(runtimeStore, "config.yaml"),
        JSON.stringify({ mcp: { executables: [process.execPath] } }),
      );
    }
    if (packages === "all" || packages.includes("skills")) {
      const managedSkillDirectory = join(runtimeStore, "skills", managedSkillName);
      await mkdir(managedSkillDirectory, { recursive: true });
      await writeFile(
        join(managedSkillDirectory, "SKILL.md"),
        `---\nname: ${managedSkillName}\ndescription: Exercise the real Runtime skill lifecycle.\n---\n\nRun the Runtime HTTP E2E suite.\n`,
      );
    }
    provider = await startFakeProvider(() => providerGate, modelCatalogFault);
    providerBaseUrl = provider.baseUrl;

    await startRunnerProcess(readyBefore);
    await startRuntimeProcess({ readyBefore });
  }, runtimeFixtureStartupMilliseconds);

  afterAll(async () => {
    // Vitest leaves time to reap the processes after the fixture's graceful shutdown deadline.
    const deadline = setTimeout(() => {
      runtime?.child.kill("SIGKILL");
      processRunner?.child.kill("SIGKILL");
    }, runtimeFixtureGracefulShutdownMilliseconds);
    try {
      const failures: unknown[] = [];
      for (const close of [
        closeClient,
        stopRuntimeProcess,
        stopRunnerProcess,
        () => provider?.close(),
      ]) {
        try {
          await close();
        } catch (cause) {
          failures.push(cause);
        }
      }
      if (failures.length === 1) throw failures[0];
      if (failures.length > 1)
        throw new AggregateError(failures, "runtime HTTP fixture shutdown failed");
      await removeFixtureDirectory(suiteRoot);
    } finally {
      clearTimeout(deadline);
    }
  }, runtimeFixtureGracefulShutdownMilliseconds + defaultTestDeadlineMilliseconds);

  return {
    suiteRoot,
    shippedPluginsDirectory,
    worktreeWriterExecutable,
    root,
    runtimeHome,
    runtimeStore,
    initialManagedInstallation,
    get baseUrl() {
      return current().baseUrl;
    },
    get localToken() {
      return current().localToken;
    },
    mcpFixturePath,
    get providerBaseUrl() {
      return providerBaseUrl;
    },
    get processOutput() {
      return processOutput;
    },
    get workspaceId() {
      return current().workspaceId;
    },
    async startTarget(sessionId: SessionId) {
      const {
        card: { session },
        current: { start },
      } = await current().client.sessions.get(sessionId);
      if (!start.allowed || !start.condition)
        throw new Error(`Cannot start in ${sessionId}: ${start.reason}`);
      return {
        kind: "existing" as const,
        sessionId,
        historyId: session.historyId,
        condition: start.condition.token,
      };
    },
    async steerTarget(session: { id: string; historyId: string }, rootRunId: string) {
      const { run } = await current().client.runs.get({
        sessionId: session.id,
        historyId: session.historyId,
        runId: rootRunId,
      });
      if (!run.actions.steer.allowed || !run.actions.steer.condition)
        throw new Error("missing steering condition");
      return {
        sessionId: session.id,
        historyId: session.historyId,
        rootRunId,
        condition: run.actions.steer.condition.token,
      };
    },
    async deletionTarget(sessionId: SessionId): Promise<DeleteSessionRequest> {
      const {
        card: { session, lastRootId },
      } = await current().client.sessions.get(sessionId);
      return {
        sessionId,
        historyId: session.historyId,
        version: session.version,
        expectedLatestRootId: lastRootId ?? null,
      };
    },
    async workspacePath(workspaceId: string | undefined) {
      if (!workspaceId) throw new Error("session does not have a workspace");
      const { items } = await current().client.workspaces.list({ workspaceId });
      if (items.length !== 1 || !items[0]?.root.hostPath)
        throw new Error("no workspace path for " + workspaceId);
      return items[0].root.hostPath;
    },
    async resolveWorkspaceId(path: string) {
      return (await current().client.workspaces.resolve({ kind: "hostPath", path })).id;
    },
    get client() {
      return current().client;
    },
    get discovery() {
      return current().discovery;
    },

    set providerGate(gate: ProviderGate | undefined) {
      providerGate = gate;
    },
    getInstallation,
    packageNamed,
    installationServer,
    async program() {
      const programs = await current().client.host.executables().autoPagingToArray();
      const [program] = programs;
      if (programs.length !== 1 || !program?.enabled)
        throw new Error("Node program not admitted in the test Runtime");
      return program;
    },
    async stdio(args: string[] = []) {
      const { id, version } = await this.program();
      return { transport: "stdio" as const, executable: { id, version }, args };
    },
    async mcpToolID(serverId: string, name: string) {
      const tools = await current().client.tools.list().autoPagingToArray();
      const tool = tools.find(
        ({ identity }) =>
          identity.origin === "mcp" && identity.serverId === serverId && identity.name === name,
      );
      if (!tool) throw new Error(`No visible MCP identity for ${serverId} / ${name}`);
      return tool.identity;
    },
    awaitMCPTools,
    // A later product build of a shipped package, adopted at the next startup.
    async rebuildPackage(name: string) {
      const directory = join(distribution, "plugins", name);
      await appendFile(join(directory, "plugin.json"), "\n");
      await authorTestPackage(directory);
    },
    startRuntimeProcess,
    stopRuntimeProcess,
    killRuntimeProcess,
    createRuntimeClient: (fetch?: typeof globalThis.fetch, browser?: BrowserUse) =>
      current().connect(fetch, browser),
    async openBrowserClient(
      browser: BrowserUse,
      source: Parameters<typeof connectComponentClient>[2],
      signal?: AbortSignal,
      options?: { mutationStorage?: MutationJournalStorage; fetch?: typeof globalThis.fetch },
    ) {
      const { baseUrl, localToken, discovery } = current();
      return connectComponentClient(
        createHttpTransport({ baseUrl, localToken, browser, fetch: options?.fetch }),
        discovery,
        source,
        { signal, mutationStorage: options?.mutationStorage },
      );
    },
    postRPC,
    postRPCDocument,
    startCLI,
  };
}
