import {
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
} from "@flame/runtime-client";
import { HTTP_HEADERS, HTTP_ENDPOINTS } from "@flame/runtime-client/wire";
import { afterEach, expect, it, vi } from "vitest";
import { runtimeRequestMeta } from "@/app/runtimeProtocol";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { definePlugin } from "@/extensions/definePlugin";
import { PluginStorageError } from "@/extensions/storage";
import { createAgent } from "@/features/agent/adapters/agent";
import { createRuntimeConnection } from "@/features/connection/adapters/runtimeConnection";
import { bindGoalRuntime } from "@/features/goal/adapters/runtimeGoalCommandsGateway";
import { createGoals } from "@/features/goal/application/goals";
import { NotificationFeed } from "@/features/notifications/public/notifications";
import { createSessionImport } from "../../../../../plugins/trajectory/component/importSession";
import { WORKSPACE_SETTINGS_VIEW } from "@/lib/navigation";
import { createMemoryNavigator } from "@/test/memoryNavigator";
import { createBrowserHost } from "@/platform/browserHost";
import { createProviderGate } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { collectRunEvents, originalOpeningEvents, within } from "./observation";
import { MemoryMutationStorage } from "./mutationStorage";

const distributionInstructions = "You assist with the team's research and reporting.";
const fixture = useRuntimeFixture("runtime-credentials", {
  packages: ["goals", "memory", "providers", "schedules"],
  instructions: distributionInstructions,
  withLocalToken: true,
});

afterEach(() => vi.unstubAllGlobals());

it("dispatches both commands after the desktop host supplies its local credential", async () => {
  const browserStorage = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => browserStorage.get(key) ?? null,
    setItem: (key: string, value: string) => browserStorage.set(key, value),
    removeItem: (key: string) => browserStorage.delete(key),
  });
  const endpoint = fixture.baseUrl;
  const localToken = fixture.localToken;
  if (!localToken) throw new Error("the Runtime did not create its local credential");
  const workspace = { path: fixture.root };
  const source = await fixture.client.sessions.create({
    workspaceId: await fixture.resolveWorkspaceId(workspace.path),
    title: "Imported after desktop startup",
  });
  const sourceId = asSessionId(source.card.session.id);
  const { artifact } = await fixture.client.sessions.export(sourceId, "json");
  if (!artifact) throw new Error("the Runtime did not export a Session artifact");
  await fixture.client.sessions.delete(await fixture.deletionTarget(sourceId));
  const projectInstructions = "Cite the current data collection date.";
  const project = await fixture.client.projects.create({
    name: "Desktop research",
    instructions: projectInstructions,
  });
  const goalSession = await fixture.client.sessions.create({
    workspaceId: await fixture.resolveWorkspaceId(workspace.path),
    projectId: project.id,
  });
  const goalSessionId = asSessionId(goalSession.card.session.id);
  const gate = createProviderGate("E2E_GOAL_AFTER_CREDENTIAL");
  fixture.providerGate = gate;

  let credential: string | undefined;
  const connection = createRuntimeConnection(
    {
      ...createBrowserHost(),
      kind: "desktop",
      async bootstrap() {
        return {
          runtime: { endpoint, localToken: credential },
          localFilesystemEndpoint: endpoint,
        };
      },
    },
    runtimeRequestMeta,
    new MemoryMutationStorage(),
  );
  const notices: string[] = [];
  const notifications = new NotificationFeed(({ level }) => notices.push(level));
  const navigator = createMemoryNavigator();
  const agent = createAgent(
    connection.client,
    navigator,
    connection.stream,
    connection.scope,
    notifications,
  );
  const importOwner = new AbortController();
  const { signal } = importOwner;
  const goals = createGoals();
  const preferences = new Map<string, unknown>();
  let kernel: Awaited<ReturnType<typeof startKernel>> | undefined;
  try {
    await connection.initialize();
    kernel = await startKernel([
      definePlugin({
        name: "flame.test.desktop-runtime-credential",
        setup({ lifetime }) {
          const binding = connection.bind({
            lifetime,
            storage: {
              get: preferences.get.bind(preferences),
              set: preferences.set.bind(preferences),
              remove: preferences.delete.bind(preferences),
              clear: preferences.clear.bind(preferences),
              keys: () => [...preferences.keys()],
            },
          });
          lifetime.defer(binding.dispose);
          lifetime.defer(
            bindGoalRuntime(agent.access, connection.client, goals.commands, connection.scope),
          );
        },
      }),
    ]);
    agent.start();
    await connection.access.status.refresh();
    expect(connection.access.status.snapshot()).toMatchObject({
      phase: "unavailable",
      observation: null,
      failure: { reason: "unauthenticated" },
    });
    credential = localToken;
    await connection.access.status.refresh();
    expect(connection.access.status.snapshot()).toMatchObject({ phase: "ready", failure: null });
    navigator.go({
      session: goalSessionId,
      view: WORKSPACE_SETTINGS_VIEW,
      settings: "connection",
      dock: "files",
    });
    const runtimeEndpoint = connection.access.endpoint;
    expect(runtimeEndpoint.usesDefaultRuntimeConnection()).toBe(true);
    expect(runtimeEndpoint.applyRuntimeEndpoint(endpoint, "rejected-local-credential")).toEqual({
      kind: "applied",
      endpoint,
      changed: true,
    });
    expect(runtimeEndpoint.usesDefaultRuntimeConnection()).toBe(false);
    await connection.access.status.refresh();
    expect(connection.access.status.snapshot()).toMatchObject({
      phase: "unavailable",
      failure: { reason: "unauthenticated" },
    });
    expect(navigator.get()).toMatchObject({
      session: "",
      view: WORKSPACE_SETTINGS_VIEW,
      settings: "connection",
      dock: null,
    });
    expect(runtimeEndpoint.resetRuntimeEndpoint()).toEqual({
      kind: "applied",
      endpoint,
      changed: true,
    });
    expect(runtimeEndpoint.usesDefaultRuntimeConnection()).toBe(true);
    await connection.access.status.refresh();
    expect(connection.access.status.snapshot()).toMatchObject({ phase: "ready", failure: null });
    expect(navigator.get()).toMatchObject({
      session: goalSessionId,
      view: WORKSPACE_SETTINGS_VIEW,
      settings: "connection",
      dock: null,
    });
    const supported = connection.access.capabilities.hasCapability;
    expect(supported("sessionExport")).toBe(true);
    expect(supported("goals")).toBe(true);

    const goalCommands = goals.commands.capture();
    if (!goalCommands) throw new Error("the Goal command target was not bound");
    const objective = "E2E_GOAL_AFTER_CREDENTIAL verify desktop startup.";
    const [importOutcome, goalOutcome] = await Promise.allSettled([
      createSessionImport()(
        {
          runtime: connection.client(),
          track: (operation) => operation(signal),
          openSession: (sessionId, options) =>
            agent.access.openExistingAgentSession(sessionId, signal, options),
        },
        { signal, pickTextFile: async () => JSON.stringify(artifact) },
        (key) => key,
      ),
      goalCommands.start({ sessionId: goalSessionId, objective }),
    ]);
    expect.soft(importOutcome).toEqual({ status: "fulfilled", value: "import.success" });
    expect.soft(agent.access.getActiveSessionId()).toBe(sourceId);
    expect.soft(goalOutcome).toEqual({ status: "fulfilled", value: undefined });

    await expect(fixture.client.sessions.get(sourceId)).resolves.toMatchObject({
      card: {
        session: {
          id: sourceId,
          title: source.card.session.title,
        },
      },
    });
    await expect(fixture.client.goals.get(goalSessionId)).resolves.toMatchObject({
      sessionId: goalSessionId,
      objective,
      status: "active",
    });
    await within(
      gate.arrived.promise,
      "the model request with distribution and Project instructions",
    );
    const system = JSON.stringify(gate.request?.messages?.find(({ role }) => role === "system"));
    expect(system).toContain(distributionInstructions);
    expect(system).toContain(projectInstructions);
    expect(system.indexOf(distributionInstructions)).toBeLessThan(
      system.indexOf(projectInstructions),
    );
    expect(system).not.toContain("You are Flame, an AI agent that works with the user");
  } finally {
    importOwner.abort();
    gate.release.resolve();
    fixture.providerGate = undefined;
    if (kernel) await stopKernel(kernel);
    goals.dispose();
    agent.dispose();
    notifications.dispose();
    await connection.dispose();
    const goal = await fixture.client.goals.get(goalSessionId);
    if (goal) await fixture.client.goals.clear(goal);
    await fixture.client.sessions.delete(await fixture.deletionTarget(goalSessionId));
    const imported = (await fixture.client.sessions.list().autoPagingToArray()).some(
      ({ session: { id } }) => id === sourceId,
    );
    if (imported) await fixture.client.sessions.delete(await fixture.deletionTarget(sourceId));
  }
}, 30_000);

it("reconnects Web and Desktop to the same registered Runtime and original approval", async () => {
  const endpoint = fixture.baseUrl;
  const token = fixture.localToken;
  if (!token) throw new Error("the test Runtime has no owner token");
  const webPreferences = new Map<string, unknown>();
  const desktopPreferences = new Map<string, unknown>();
  const connect = async (
    kind: "web" | "desktop",
    preferences: Map<string, unknown>,
    set: (key: string, value: unknown) => void = preferences.set.bind(preferences),
  ) => {
    const connection = createRuntimeConnection(
      {
        ...createBrowserHost(),
        kind,
        bootstrap: async () => ({
          runtime: { endpoint: "http://127.0.0.1:1" },
          localFilesystemEndpoint: null,
        }),
      },
      runtimeRequestMeta,
      new MemoryMutationStorage(),
    );
    await connection.initialize();
    const finalizers: (() => Promise<void>)[] = [];
    const binding = connection.bind({
      lifetime: {
        defer(close) {
          const dispose = async () => {
            await close();
          };
          finalizers.push(dispose);
          return { [Symbol.asyncDispose]: dispose };
        },
      },
      storage: {
        get: preferences.get.bind(preferences),
        set,
        remove: preferences.delete.bind(preferences),
        clear: preferences.clear.bind(preferences),
        keys: () => [...preferences.keys()],
      },
    });
    let closed = false;
    return {
      ...connection,
      async close() {
        if (closed) return;
        closed = true;
        binding.dispose();
        for (const close of finalizers) await close();
        await connection.dispose();
      },
    };
  };

  let registrationSaved = false;
  const saveOneRegistration = (key: string, value: unknown) => {
    if (registrationSaved) throw new PluginStorageError("preferences refused another write");
    webPreferences.set(key, value);
    registrationSaved = true;
  };
  const web = await connect("web", webPreferences, saveOneRegistration);
  const desktop = await connect("desktop", desktopPreferences);
  try {
    await expect(
      web.access.endpoint.trustRuntime(endpoint, "Shared Runtime", "", ""),
    ).resolves.toMatchObject({ kind: "rejected", reason: "token_required" });
    expect(web.access.endpoint.trustedRuntime()).toBeUndefined();
    const registered = await web.access.endpoint.trustRuntime(
      endpoint,
      "Shared Runtime",
      "",
      token,
    );
    expect(registered).toMatchObject({ kind: "applied", endpoint });
    const registration = web.access.endpoint.trustedRuntime();
    if (!registration) throw new Error("registration did not capture the Runtime store");
    const { store } = registration;
    expect(web.access.endpoint.forgetTrustedRuntime()).toMatchObject({
      kind: "rejected",
      reason: "storage_failed",
    });
    expect(web.access.endpoint.currentRuntimeEndpoint()).toBe(endpoint);
    expect(web.access.endpoint.trustedRuntime()).toEqual(registration);
    expect(JSON.stringify([...webPreferences])).not.toContain(token);
    const preflight = await fetch(endpoint + HTTP_ENDPOINTS.rpc.path, {
      method: "OPTIONS",
      headers: {
        Origin: "wails://localhost",
        "Access-Control-Request-Method": "POST",
        "Access-Control-Request-Headers": HTTP_HEADERS.scope,
      },
    });
    expect(preflight.headers.get("Access-Control-Allow-Headers")?.toLowerCase()).toContain(
      HTTP_HEADERS.scope.toLowerCase(),
    );
    const rejected = await desktop.access.endpoint.trustRuntime(
      endpoint,
      "Wrong store",
      "other-store",
      token,
    );
    expect(rejected).toMatchObject({ kind: "rejected", reason: "trust_failed" });
    expect(desktop.access.endpoint.trustedRuntime()).toBeUndefined();
    const attempted = createFlameClient(
      createHttpTransport({
        baseUrl: endpoint,
        localToken: token,
        expectedRuntimeStore: "other-store",
      }),
    );
    try {
      await expect(attempted.sessions.list()).rejects.toThrow();
    } finally {
      await attempted.close();
    }
    await web.access.status.refresh();
    const session = await web
      .client()
      .sessions.create({ workspaceId: fixture.workspaceId, title: "Original remote task" });
    const start = await web.client().runs.start({
      sessionId: asSessionId(session.card.session.id),
      input: [{ type: "text", text: "E2E_APPROVAL run the command after approval." }],
    });
    const runId = asRunId(start.result.runId);
    const events = await collectRunEvents(originalOpeningEvents(start));
    expect(events.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "waiting" },
    });
    const original = (await web.client().interrupts.list({ rootRunId: runId })).items[0]
      ?.interrupts[0];
    if (original?.type !== "approval")
      throw new Error("Runtime did not retain an original approval");
    await web.close();
    expect(
      (await desktop.access.endpoint.trustRuntime(endpoint, "Shared Runtime", store, token)).kind,
    ).toBe("applied");
    await desktop.access.status.refresh();
    const saved = await desktop.client().sessions.get(asSessionId(session.card.session.id));
    expect(saved.card.session.workspaceId).toBe(session.card.session.workspaceId);
    expect(
      (await desktop.client().interrupts.list({ rootRunId: runId })).items[0]?.interrupts[0],
    ).toEqual(original);
    const resumed = await desktop.client().runs.respond({
      runId,
      responses: [{ itemId: original.itemId, response: { type: "approval", decision: "approve" } }],
    });
    await collectRunEvents(originalOpeningEvents(resumed));
    const browserAgain = await connect("web", webPreferences, saveOneRegistration);
    try {
      expect(browserAgain.access.endpoint.applyRuntimeEndpoint(endpoint, token).kind).toBe(
        "applied",
      );
      await expect(
        browserAgain.client().interrupts.list({ rootRunId: runId }),
      ).resolves.toMatchObject({ items: [] });
      await expect(
        browserAgain
          .client()
          .runs.get({
            sessionId: session.card.session.id,
            historyId: session.card.session.historyId,
            runId: runId,
          })
          .then(({ run }) => run),
      ).resolves.toMatchObject({
        id: runId,
        status: "finished",
      });
    } finally {
      await browserAgain.close();
    }

    const reopened = await connect("desktop", desktopPreferences);
    try {
      expect(reopened.access.endpoint.trustedRuntime()).toEqual({
        endpoint,
        name: "Shared Runtime",
        store,
      });
      expect(reopened.access.endpoint.hasRuntimeAccessToken()).toBe(false);
      expect(reopened.access.endpoint.applyRuntimeEndpoint(endpoint, token).kind).toBe("applied");
      const retained = await reopened.client().sessions.get(asSessionId(session.card.session.id));
      expect(retained.card.session.id).toBe(session.card.session.id);
      expect(reopened.access.endpoint.forgetTrustedRuntime()).toMatchObject({
        kind: "applied",
        endpoint: reopened.access.endpoint.defaultRuntimeEndpoint(),
      });
      expect(reopened.access.endpoint.trustedRuntime()).toBeUndefined();
    } finally {
      await reopened.close();
    }
  } finally {
    await desktop.close();
    await web.close();
  }
}, 35_000);
