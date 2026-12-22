import { asRunId, asSessionId } from "@flame/runtime-client";
import { expect, it } from "vitest";
import { readWorkInboxRuns } from "../../../../../plugins/knowledgebase/component/workInboxRuns";
import { createProviderGate, unavailableProviderStatus } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { awaitRun, within } from "./observation";

const fixture = useRuntimeFixture("work-inbox", { packages: ["providers"] });

it("reports older failed runs by session title and distinguishes an incomplete scan", async () => {
  const runtime = fixture.client;
  const signal = new AbortController().signal;
  await expect(readWorkInboxRuns(runtime, signal)).resolves.toEqual({
    requests: [],
    issues: [],
    failures: [],
  });

  const title = "Older session needing attention";
  const session = await runtime.sessions.create({ title, workspaceId: fixture.workspaceId });
  const gate = createProviderGate("E2E_WORK_INBOX_FAILURE", {
    failureStatus: unavailableProviderStatus,
  });
  fixture.providerGate = gate;
  const failed = await runtime.runs.start({
    target: await fixture.startTarget(asSessionId(session.card.session.id)),
    input: [{ kind: "text", text: gate.marker }],
  });
  await within(gate.arrived.promise, "the older run reaching its provider");
  gate.release.resolve();
  await awaitRun(fixture.client, failed);
  fixture.providerGate = undefined;
  const blocked = await runtime.sessions.get(asSessionId(session.card.session.id));
  expect(blocked.current.start).toEqual({ allowed: false, reason: "effect_unresolved" });

  const newer = await runtime.sessions.create({ workspaceId: fixture.workspaceId });
  const sessionId = asSessionId(newer.card.session.id);
  const opening = await runtime.runs.start({
    target: await fixture.startTarget(sessionId),
    input: [{ kind: "text", text: "Reply briefly." }],
  });
  await awaitRun(fixture.client, opening);
  // Fork the committed turn to fill both catalogs with distinct Sessions and Runs.
  const fromRunId = asRunId(opening.runId);
  for (let index = 1; index < 100; index += 1) {
    const review = await runtime.history.preview({
      sessionId,
      historyId: newer.card.session.historyId,
      kind: "fork",
      boundary: { position: "through", runId: fromRunId },
      destination: {
        title: `Completed fork ${index}`,
        workspaceId: newer.card.session.workspaceId,
      },
    });
    await runtime.history.fork(review);
  }

  const first = await runtime.runs.list({ status: ["finished"] }, signal);
  expect(first.items).toHaveLength(50);
  expect(first.next).toBeTruthy();
  expect(first.items.every((run) => run.outcome?.kind === "completed")).toBe(true);
  const sessionPage = await runtime.sessions.list({}, signal);
  expect(sessionPage.next).toBeTruthy();
  expect(sessionPage.items.some(({ session: { id } }) => id === session.card.session.id)).toBe(
    false,
  );
  await expect(readWorkInboxRuns(runtime, signal)).resolves.toMatchObject({
    requests: [],
    issues: [
      {
        run: { id: failed.runId, outcome: { kind: "failed" } },
        state: "inboxUnconfirmed",
        title,
      },
    ],
    failures: [],
  });

  const disconnectedPage = fixture.createRuntimeClient(async (input, init) => {
    const request = JSON.parse(String(init?.body)) as {
      method: string;
      params: { cursor?: string };
    };
    if (request.method === "runs.list" && request.params.cursor === first.next)
      throw new Error("connection interrupted on the next run page");
    return fetch(input, init);
  });
  try {
    const partial = await readWorkInboxRuns(disconnectedPage, signal);
    expect(partial.issues).toEqual([]);
    expect(partial.failures).toHaveLength(1);
  } finally {
    await disconnectedPage.close();
  }
}, 60_000);
