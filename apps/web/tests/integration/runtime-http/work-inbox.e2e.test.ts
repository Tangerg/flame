import { CursorPager } from "@flame/component-sdk";
import { asRunId, asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { expect, it } from "vitest";
import { readInboxBackground } from "../../../../../plugins/knowledgebase/component/projectChecks";
import { readWorkInboxRuns } from "../../../../../plugins/knowledgebase/component/workInboxRuns";
import { createProviderGate } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { answerText, awaitRun, waitingSet, within } from "./observation";

const fixture = useRuntimeFixture({ packages: ["providers"] });

it("keeps questions and new failures across inbox pages without duplicating copied failures", async () => {
  const runtime = fixture.client;
  const signal = new AbortController().signal;
  await expect(readWorkInboxRuns(runtime, signal)).resolves.toEqual({
    requests: [],
    issues: [],
    failures: [],
    stale: false,
  });

  const title = "Older session needing attention";
  const project = await runtime.projects.create({ name: "Invoice migration" });
  const session = await runtime.sessions.create({
    title,
    projectId: project.id,
    workspaceId: fixture.workspaceId,
  });
  async function failRun(id: string) {
    const gate = createProviderGate("E2E_WORK_INBOX_FAILURE", { failure: "lostReply" });
    fixture.providerGate = gate;
    try {
      const run = await runtime.runs.start({
        target: await fixture.startTarget(asSessionId(id)),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the run reaching its provider");
      gate.release.resolve();
      await awaitRun(runtime, run);
      return run.runId;
    } finally {
      fixture.providerGate = undefined;
    }
  }
  const failedRunId = await failRun(session.card.session.id);
  const copyReview = await runtime.history.preview({
    sessionId: asSessionId(session.card.session.id),
    historyId: session.card.session.historyId,
    kind: "fork",
    boundary: { position: "through", runId: asRunId(failedRunId) },
    destination: { title: "Copy of the earlier task", workspaceId: fixture.workspaceId },
  });
  const copy = await runtime.history.fork(copyReview);
  const { card } = await runtime.sessions.get(asSessionId(copy.session.id));
  expect(card.lastRoot?.outcome.kind).toBe("failed");
  expect(card.lastRoot?.id).toBeTruthy();
  expect(card.lastRoot?.inherited).toBe(true);
  expect(card.lastRoot?.id).not.toBe(failedRunId);
  expect(card.session.lastActivityAt).toBe(card.session.createdAt);

  const newer = await runtime.sessions.create({
    title: "Release review",
    workspaceId: fixture.workspaceId,
  });
  const sessionId = asSessionId(newer.card.session.id);
  const opening = await runtime.runs.start({
    target: await fixture.startTarget(sessionId),
    input: [{ kind: "text", text: "Reply briefly." }],
  });
  await awaitRun(fixture.client, opening);
  // Keep the failed session off the first page.
  const fromRunId = asRunId(opening.runId);
  for (let index = 2; index < 100; index += 1) {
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

  await expect(readWorkInboxRuns(runtime, signal)).resolves.toMatchObject({
    requests: [],
    issues: [
      {
        id: failedRunId,
        outcome: { kind: "failed" },
        at: expect.any(String),
        state: "inboxFailed",
        title,
      },
    ],
    failures: [],
  });

  const waiting = await runtime.runs.start({
    target: await fixture.startTarget(sessionId),
    input: [{ kind: "text", text: "E2E_HITL ask before continuing." }],
  });
  const set = await waitingSet(runtime, waiting);
  const question = { title: "Release review", request: set.requests[0] };
  const before = await readWorkInboxRuns(runtime, signal);
  expect(before).toMatchObject({
    requests: [question],
    issues: [{ id: failedRunId }],
    failures: [],
    stale: false,
  });

  const sessionPage = await runtime.sessions.list({}, signal);
  expect(sessionPage.next).toBeTruthy();
  expect(sessionPage.items.some(({ session: { id } }) => id === session.card.session.id)).toBe(
    false,
  );
  let interruptRequests = false;
  const disconnectedPage = fixture.createRuntimeClient(async (input, init) => {
    const request = JSON.parse(String(init?.body)) as {
      method: string;
      params: { cursor?: string };
    };
    if (request.method === "sessions.list" && request.params.cursor) {
      throw new Error("connection interrupted on the next session page");
    }
    if (request.method === "requests.list" && interruptRequests) {
      throw new Error("connection interrupted while reading requests");
    }
    return fetch(input, init);
  });
  const reading = Promise.withResolvers<void>();
  const resume = Promise.withResolvers<void>();
  const delayed = fixture.createRuntimeClient(async (input, init) => {
    if (JSON.parse(String(init?.body)).method === "requests.list") {
      reading.resolve();
      await resume.promise;
    }
    return fetch(input, init);
  });
  try {
    const partial = await readWorkInboxRuns(disconnectedPage, signal);
    expect(partial.requests).toMatchObject([question]);
    expect(partial.issues).toEqual([]);
    expect(partial.failures).toHaveLength(1);
    expect(partial.stale).toBe(false);

    const pageLost = await readWorkInboxRuns(disconnectedPage, signal, before);
    expect(pageLost.issues).toEqual(before.issues);
    expect(pageLost.requests).toEqual(before.requests);
    expect(pageLost.failures).toHaveLength(1);
    expect(pageLost.stale).toBe(true);

    interruptRequests = true;
    const offline = await readWorkInboxRuns(disconnectedPage, signal, pageLost);
    expect(offline.issues).toEqual(before.issues);
    expect(offline.requests).toEqual(before.requests);
    expect(offline.failures).toHaveLength(2);
    expect(offline.stale).toBe(true);
    await expect(readWorkInboxRuns(runtime, signal, offline)).resolves.toEqual(before);

    const refreshing = readWorkInboxRuns(delayed, signal, before);
    await within(reading.promise, "the inbox requesting open questions");
    await runtime.runs.respond(answerText(set, "Yes"));
    await awaitRun(runtime, waiting);
    const answered = await readWorkInboxRuns(disconnectedPage, signal, offline);
    expect(answered.requests).toEqual([]);
    expect(answered.issues).toEqual(before.issues);
    expect(answered.failures).toHaveLength(2);

    const retry = await runtime.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_HITL Retry the earlier task." }],
    });
    const retrySet = await waitingSet(runtime, retry);
    resume.resolve();
    await expect(refreshing).resolves.toMatchObject({
      requests: [{ title, projectId: project.id, request: retrySet.requests[0] }],
      issues: [],
      failures: [],
      stale: false,
    });
    await runtime.runs.respond(answerText(retrySet, "Yes"));
    await awaitRun(runtime, retry);
  } finally {
    resume.resolve();
    await delayed.close();
    await disconnectedPage.close();
  }
  await expect(readWorkInboxRuns(runtime, signal, before)).resolves.toEqual({
    requests: [],
    issues: [],
    failures: [],
    stale: false,
  });

  const next = await failRun(copy.session.id);
  await expect(readWorkInboxRuns(runtime, signal)).resolves.toMatchObject({
    issues: [{ id: next, title: copy.session.title }],
    failures: [],
    stale: false,
  });
}, 60_000);

it("discards a project page and inbox entries when the Runtime no longer admits the reader", async () => {
  const projects = await Promise.all([
    fixture.client.projects.create({ name: "First review" }),
    fixture.client.projects.create({ name: "Second review" }),
  ]);
  let authorized = true;
  const reader = fixture.createRuntimeClient((input, init) => {
    const headers = new Headers(init?.headers);
    if (!authorized) headers.delete(HTTP_HEADERS.authorization);
    return fetch(input, { ...init, headers });
  });
  const signal = new AbortController().signal;
  const pages = new CursorPager(signal, (cursor, signal) =>
    reader.projects.list({ cursor, limit: 1 }, signal),
  );
  try {
    const background = await readInboxBackground(reader, projects, signal);
    expect(background.values.size).toBe(projects.length);
    await pages.refresh();
    const first = pages.snapshot()?.value;
    expect(first?.next).toBeTruthy();
    await pages.move("next");
    expect(pages.snapshot()?.cursors).toEqual([first?.next]);

    authorized = false;
    await pages.refresh();
    expect(pages.snapshot()?.error).toMatchObject({ status: 401 });
    expect(pages.snapshot()?.value).toBeUndefined();
    expect(pages.snapshot()?.cursors).toEqual([]);
    const refused = await readInboxBackground(reader, projects, signal, background);
    expect(refused.failures.size).toBe(projects.length);
    expect(refused.values.size).toBe(0);
    await expect(readWorkInboxRuns(reader, signal)).rejects.toMatchObject({ status: 401 });

    authorized = true;
    await pages.refresh();
    expect(pages.snapshot()?.value?.items).toEqual(first?.items);
  } finally {
    await reader.close();
  }
});

it("keeps each project's last background status only until it can be checked again", async () => {
  const { client } = fixture;
  const first = await client.projects.create({ name: "Annual report" });
  const second = await client.projects.create({ name: "Release checklist" });
  const projects = [first, second];
  const signal = new AbortController().signal;
  async function pauseBoth(paused: boolean) {
    for (const { id: projectId } of projects) {
      const { policy } = await client.projects.background({ projectId });
      await client.projects.setBackground({ projectId, policy: { ...policy, paused } });
    }
  }
  await pauseBoth(true);
  const interrupted = fixture.createRuntimeClient(async (input, init) => {
    const request = JSON.parse(String(init?.body)) as {
      method: string;
      params: { projectId?: string };
    };
    if (request.method === "projects.background" && request.params.projectId === first.id) {
      throw new Error("connection interrupted while reading one project");
    }
    return fetch(input, init);
  });
  try {
    const partial = await readInboxBackground(interrupted, projects, signal);
    expect(partial.values).toEqual(new Map([[second.id, true]]));
    expect([...partial.failures.keys()]).toEqual([first.id]);
    expect(partial.stale).toBe(false);
    const complete = await readInboxBackground(client, projects, signal, partial);
    expect(complete.values.get(first.id)).toBe(true);
    expect(complete.failures.size).toBe(0);

    await pauseBoth(false);
    const refresh = await readInboxBackground(interrupted, projects, signal, complete);
    expect(refresh.values.get(first.id)).toBe(true);
    expect(refresh.values.get(second.id)).toBe(false);
    expect(refresh.stale).toBe(true);
    const current = await readInboxBackground(client, [first], signal, refresh);
    expect(current.values).toEqual(new Map([[first.id, false]]));
    expect(current.failures.size).toBe(0);
    expect(current.stale).toBe(false);
  } finally {
    await interrupted.close();
  }
});
