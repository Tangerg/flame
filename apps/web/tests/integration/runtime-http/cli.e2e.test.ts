import { lstat, realpath } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { RpcError, asRunId, asSegmentId, asSessionId } from "@flame/runtime-client";
import { createProviderGate } from "./fakeProvider";
import { collectRunEvents, originalOpeningEvents, within } from "./observation";
import { useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: CLI", () => {
  const fixture = useRuntimeFixture("cli", { packages: ["providers"] });
  const sessionIDs = async () =>
    (await fixture.client.sessions.list().autoPagingToArray())
      .map(({ session: { id } }) => id)
      .sort();

  it("leaves the Session catalog unchanged when the first Run is refused", async () => {
    const before = await sessionIDs();
    const command = fixture.startCLI([
      "--provider",
      "unavailable-provider",
      "--model",
      "unavailable-model",
      "run",
      "E2E_RUN use the selected provider.",
    ]);
    try {
      const result = await within(command.done, "refusal of the first CLI Run");
      expect(result.code).toBe(1);
      expect(result.stderr).toContain("model_unavailable");
      await expect(sessionIDs()).resolves.toEqual(before);
    } finally {
      if (command.child.exitCode === null) command.child.kill("SIGKILL");
      await command.done;
    }
  }, 30_000);

  it.each([
    { workspace: "the Runtime default workspace", useWorkspaceFlag: false },
    { workspace: "the requested workspace", useWorkspaceFlag: true },
  ])(
    "returns the committed Session and first Run in $workspace",
    async ({ useWorkspaceFlag }) => {
      const before = await sessionIDs();
      const expectedWorkspace = useWorkspaceFlag
        ? fixture.root
        : fixture.serverInfo.defaultWorkspace.path;
      const command = fixture.startCLI([
        "run",
        "--json",
        ...(useWorkspaceFlag ? ["--workspace", fixture.root] : []),
        "E2E_RUN complete the first Run in this Session.",
      ]);
      try {
        const result = await within(command.done, "completion of the first CLI Run");
        expect(result, result.stderr).toMatchObject({ code: 0 });
        const { runId, sessionId } = JSON.parse(result.stdout) as {
          runId: string;
          sessionId: string;
        };
        const session = await fixture.client.sessions.get(asSessionId(sessionId));
        expect(
          await realpath(await fixture.workspacePath(session.card.session.workspaceId)),
        ).toEqual(await realpath(expectedWorkspace));
        await expect(sessionIDs()).resolves.toEqual([...before, sessionId].sort());
        await expect(
          fixture.client.runs.list({ sessionId: asSessionId(sessionId) }),
        ).resolves.toMatchObject({
          items: [{ id: runId, sessionId, status: "finished", outcome: { kind: "completed" } }],
        });
      } finally {
        if (command.child.exitCode === null) command.child.kill("SIGKILL");
        await command.done;
      }
    },
    30_000,
  );

  it("completes an older Session by ID even when it is outside the first page", async () => {
    const title = "A Session older than the first catalog page";
    const workspace = { path: fixture.root };
    const older = await fixture.client.sessions.create({
      title,
      workspaceId: await fixture.resolveWorkspaceId(workspace.path),
    });
    const pageSize = 100;
    for (let index = 0; index < pageSize; index++) {
      await fixture.client.sessions.create({
        title: `More recent Session ${index}`,
        workspaceId: await fixture.resolveWorkspaceId(workspace.path),
      });
    }
    const first = await fixture.client.sessions.list({ limit: pageSize });
    expect(first.items).toHaveLength(pageSize);
    expect(first.items.some(({ session: { id } }) => id === older.card.session.id)).toBe(false);

    const prefix = older.card.session.id.slice(0, -4);
    const matching = await fixture.client.sessions.list({ idPrefix: prefix });
    expect(matching.items.map(({ session: { id } }) => id)).toEqual([older.card.session.id]);
    const differentlyCased = await fixture.client.sessions.list({ idPrefix: prefix.toUpperCase() });
    expect(differentlyCased.items).toEqual([]);
    const broad = await fixture.client.sessions.list({
      idPrefix: older.card.session.id.slice(0, 1),
      limit: 1,
    });
    if (!broad.next) throw new Error("expected a continuation for the broader prefix");
    await expect(
      fixture.client.sessions.list({ idPrefix: prefix, cursor: broad.next }),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "invalid_params",
    );

    const command = fixture.startCLI(["__complete", "sessions", "show", prefix]);
    try {
      const result = await within(command.done, "session ID completion");
      expect(result.code).toBe(0);
      expect(result.stdout.split("\n")).toContain(`${older.card.session.id}\t${title}`);
    } finally {
      if (command.child.exitCode === null) command.child.kill("SIGKILL");
      await command.done;
    }
  }, 30_000);

  it("reads the earlier pages when asked to show a saved transcript", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Paged CLI transcript",
    });
    const sessionId = asSessionId(session.card.session.id);
    const originalPrompt = "E2E_RUN preserve this earlier CLI input.";
    const runIds: string[] = [];
    for (const prompt of [originalPrompt, "E2E_RUN another turn.", "E2E_RUN most recent turn."]) {
      const opened = await fixture.client.runs.start({
        sessionId,
        input: [{ type: "text", text: prompt }],
      });
      runIds.push(opened.result.runId);
      await collectRunEvents(originalOpeningEvents(opened));
    }

    const { artifact } = await fixture.client.sessions.export(sessionId, "json");
    if (!artifact) throw new Error("expected the completed transcript");
    const largeReply = "Retained reply\n".repeat(100_000);
    const newest = runIds.at(-1);
    await fixture.client.sessions.import({
      ...artifact,
      items: artifact.items.map((item) =>
        item.type === "agentMessage" && item.runId === newest
          ? { ...item, content: [{ type: "text", text: largeReply }] }
          : item,
      ),
    });
    const recent = await fixture.client.sessions.snapshot({ sessionId });
    expect(recent.beforeItems).toBeDefined();
    expect(recent.items).toHaveLength(0);
    expect(recent.runs.map(({ id }) => id)).toEqual(runIds.slice(1));

    const command = fixture.startCLI(["sessions", "show", "--json", sessionId]);
    try {
      const result = await within(command.done, "reading the complete CLI transcript");
      expect(result.code, result.stderr).toBe(0);
      expect(result.stdout).toContain(originalPrompt);
      expect(JSON.parse(result.stdout)).toMatchObject({
        runs: runIds.map((id) => ({ id })),
        transcript: runIds.flatMap((runId) => [{ runId }, { runId }]),
      });
    } finally {
      if (command.child.exitCode === null) command.child.kill("SIGKILL");
      await command.done;
    }
  }, 30_000);

  it("joins a CLI-owned run from independent views without canceling it when a view closes", async () => {
    const observer = fixture.createSharedClient();
    const retiringView = fixture.createSharedClient();
    const gate = createProviderGate("E2E_SHARED_CLI");
    fixture.providerGate = gate;
    const session = await observer.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Shared CLI run",
    });
    const command = fixture.startCLI([
      "run",
      "--session",
      session.card.session.id,
      "--output-format",
      "streaming-json",
      "E2E_SHARED_CLI complete without tools.",
    ]);
    try {
      await within(
        Promise.race([
          gate.arrived.promise,
          command.done.then((result) => {
            throw new Error(`CLI exited before dispatch: ${result.code}: ${result.stderr}`);
          }),
        ]),
        "CLI provider dispatch",
      );
      const runs = await observer.runs.list({ sessionId: asSessionId(session.card.session.id) });
      expect(runs.items).toHaveLength(1);
      const run = runs.items[0];
      if (!run || !run.actions.steer.allowed) throw new Error("CLI run is not accepting input");
      const runId = asRunId(run.id);
      const view = await observer.sessions.snapshot({ sessionId: asSessionId(run.sessionId) });
      const position = view.runs.find((work) => work.id === runId);
      if (!position?.activeSegmentId) throw new Error("missing observation position");
      const segmentId = asSegmentId(position.activeSegmentId);
      const attached = await retiringView.runs.subscribe({ runId, segmentId, snapshot: {} });
      expect(attached.result.snapshot?.runs).toEqual(
        expect.arrayContaining([
          expect.objectContaining({
            id: run.id,
            activeSegmentId: segmentId,
            status: "running",
          }),
        ]),
      );
      await retiringView.close();
      await expect(
        observer.runs
          .get({
            sessionId: session.card.session.id,
            historyId: session.card.session.historyId,
            runId: runId,
          })
          .then(({ run }) => run),
      ).resolves.toMatchObject({
        status: "running",
        actions: { steer: run.actions.steer },
      });
      await expect(
        observer.runs.start({
          sessionId: asSessionId(session.card.session.id),
          input: [{ type: "text", text: "must not duplicate the shared run" }],
        }),
      ).rejects.toSatisfy(
        (error: unknown) =>
          error instanceof RpcError && error.data.type === "session_has_active_run",
      );
      const successor = await observer.runs.subscribe({ runId, segmentId, snapshot: {} });
      await observer.runs.steer({
        ...(await fixture.steerTarget(session.card.session, runId)),
        input: [{ type: "text", text: "Shared view steering instruction." }],
      });
      gate.release.resolve();
      const [events, result] = await within(
        Promise.all([collectRunEvents(successor.events), command.done]),
        "shared Run completion",
      );
      expect(result).toMatchObject({ code: 0 });
      expect(result.stdout).toContain(run.id);
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { kind: "completed" } },
      });
      await expect(
        observer.runs.list({ sessionId: asSessionId(session.card.session.id) }),
      ).resolves.toMatchObject({ items: [{ id: run.id, status: "finished" }] });
      await expect(lstat(join(command.home, "runtime"))).rejects.toMatchObject({ code: "ENOENT" });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      if (command.child.exitCode === null) command.child.kill("SIGKILL");
      await command.done;
      await retiringView.close();
      await observer.close();
    }
  }, 30_000);

  it("interrupts the one-shot CLI by canceling its Run while preserving the shared Runtime", async () => {
    const observer = fixture.createSharedClient();
    const gate = createProviderGate("E2E_SHARED_CANCEL");
    fixture.providerGate = gate;
    const session = await observer.sessions.create({ workspaceId: fixture.workspaceId });
    const command = fixture.startCLI([
      "run",
      "--session",
      session.card.session.id,
      "E2E_SHARED_CANCEL wait for interruption.",
    ]);
    try {
      await within(
        Promise.race([
          gate.arrived.promise,
          command.done.then((result) => {
            throw new Error(`CLI exited before interruption: ${result.code}: ${result.stderr}`);
          }),
        ]),
        "CLI dispatch before interruption",
      );
      expect(command.child.kill("SIGINT")).toBe(true);
      const result = await within(command.done, "interrupted CLI shutdown");
      expect(result).toMatchObject({ code: 130 });
      await within(gate.closed.promise, "canceled model request");
      await expect(
        observer.runs.list({ sessionId: asSessionId(session.card.session.id) }),
      ).resolves.toMatchObject({
        items: [{ status: "finished", outcome: { kind: "canceled" } }],
      });
      const next = await observer.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "Runtime remains available",
      });
      await expect(observer.sessions.get(asSessionId(next.card.session.id))).resolves.toMatchObject(
        {
          card: {
            session: {
              id: next.card.session.id,
            },
          },
        },
      );
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      if (command.child.exitCode === null) command.child.kill("SIGKILL");
      await command.done;
      await observer.close();
    }
  }, 30_000);

  it("keeps a CLI question after process exit and consumes one answer from competing views", async () => {
    const first = fixture.createSharedClient();
    const second = fixture.createSharedClient();
    const session = await first.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Shared CLI waiting",
    });
    const command = fixture.startCLI([
      "run",
      "--session",
      session.card.session.id,
      "E2E_HITL ask before continuing.",
    ]);
    try {
      const result = await within(command.done, "CLI waiting exit");
      expect(result).toMatchObject({ code: 1 });
      const runs = await first.runs.list({ sessionId: asSessionId(session.card.session.id) });
      expect(runs.items).toHaveLength(1);
      const run = runs.items[0];
      if (!run) throw new Error("CLI did not publish its run");
      expect(run.status).toBe("waiting");
      const runId = asRunId(run.id);
      const pending = await first.interrupts.list({ rootRunId: runId });
      const question = pending.items[0]?.interrupts[0];
      if (!question || question.type !== "question")
        throw new Error("CLI question was not retained");
      const resume = {
        runId,
        responses: [
          { itemId: question.itemId, response: { type: "answer" as const, answers: [["Yes"]] } },
        ],
      };
      const attempts = await Promise.allSettled([
        first.runs.respond(resume),
        second.runs.respond(resume),
      ]);
      const accepted = attempts.filter((attempt) => attempt.status === "fulfilled");
      const rejected = attempts.filter((attempt) => attempt.status === "rejected");
      expect(accepted).toHaveLength(1);
      expect(rejected).toHaveLength(1);
      expect(rejected[0]?.reason).toSatisfy(
        (error: unknown) =>
          error instanceof RpcError &&
          ["interrupt_not_open", "session_busy"].includes(error.data.type),
      );
      const winner = accepted[0];
      if (!winner) throw new Error("no view acquired the waiting continuation");
      const events = await collectRunEvents(originalOpeningEvents(winner.value));
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { kind: "completed" } },
      });
      await expect(first.interrupts.list({ rootRunId: runId })).resolves.toMatchObject({
        items: [],
      });
      await expect(
        first.runs.list({ sessionId: asSessionId(session.card.session.id) }),
      ).resolves.toMatchObject({
        items: [{ id: run.id, status: "finished" }],
      });
    } finally {
      if (command.child.exitCode === null) command.child.kill("SIGKILL");
      await command.done;
      await first.close();
      await second.close();
    }
  }, 30_000);
});
