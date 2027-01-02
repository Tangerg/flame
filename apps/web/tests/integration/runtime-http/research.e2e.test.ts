import { beforeAll, expect, it } from "vitest";
import { passageAt, passageText } from "@flame/ui";
import { operationBinding } from "@/features/plugins/application/packages";
import { METHODS } from "../../../../../plugins/knowledgebase/component/methods";
import { bindResearch } from "../../../../../plugins/knowledgebase/component/operations";
import {
  citationOf,
  findAgain,
  foundAt,
  quotesOf,
  type Quote,
} from "../../../../../plugins/knowledgebase/component/passages";
import { refusalCode } from "../../../../../plugins/knowledgebase/component/refusals";
import { readLists } from "../../../../../plugins/knowledgebase/component/useLists";
import { useRuntimeFixture } from "./fixture";
import { providerTarget } from "./observation";

const fixture = useRuntimeFixture({ packages: ["knowledgebase", "providers"] });

const NOTICE = "提前 90 天书面通知 🙂";
const SUPPORT = "Support answers within a day.";
const AGREEMENT = `# Agreement

价格每年调整一次，${NOTICE}，否则沿用旧价。
${SUPPORT}

The semantic target marker is in this line.
`;

beforeAll(async () => {
  const { client } = fixture;
  await client.providers.update({
    ...(await providerTarget(client, "openai")),
    credential: { op: "set", value: "embedding-test-key" },
    baseUrl: fixture.providerBaseUrl,
  });
  await client.models.setRole({
    ...(await client.models.role({ role: "embedding" })),
    model: { provider: "openai", model: "e2e-embedding" },
  });
});

async function openResearch(name: string) {
  const { client } = fixture;
  const { signal } = new AbortController();
  const installation = await fixture.packageNamed("flame.knowledgebase");
  const view = installation.release.components.find(({ id }) => id === "project-research")!;
  const operations = bindResearch({
    binding: operationBinding(installation, view),
    runtime: client,
    signal,
    track: (operation) => operation(signal),
  });
  const { id: project } = await client.projects.create({ name });
  return { operations, project };
}

it("follows what a conclusion cites into the next version of its material", async () => {
  const { operations, project } = await openResearch("Research");
  const content = { id: "agreement", project, title: "Agreement", source: "agreement.md" };
  await operations.command(METHODS.importText, {
    content: { ...content, text: AGREEMENT },
    expectedRevision: 0,
  });

  const [match] = await operations.ask("search", {
    project,
    query: "semantic target marker",
    limit: 1,
  });
  const found = foundAt(match!);
  const read = await operations.ask("material", { project, id: content.id, page: found.page });
  expect(passageText(read.text, found.passage)).toBe(match!.text.trim());

  const cite = (text: string, revision: number, words: string): Quote => {
    const start = text.indexOf(words);
    return {
      documentId: content.id,
      revision,
      page: 1,
      ...passageAt(text, start, start + words.length)!,
      title: content.title,
      excerpt: words,
    };
  };
  const conclusion = {
    project,
    id: "notice",
    statement: "A new price is announced.",
    reason: "3.2",
  };
  await operations.command(METHODS.acceptClaim, {
    ...conclusion,
    expectedRevision: 0,
    citations: [NOTICE, SUPPORT].map((words) => citationOf(cite(read.text, 1, words))),
  });
  const accepted = await operations.ask("claim", { project, id: conclusion.id });
  expect(accepted.state).toBe("current");
  expect(quotesOf(accepted).map(({ excerpt, state }) => [excerpt, state])).toEqual([
    [NOTICE, undefined],
    [SUPPORT, undefined],
  ]);

  await operations.command(METHODS.importText, {
    content: {
      ...content,
      text: `Signed in March.\n${AGREEMENT.replace(SUPPORT, "Support answers within a week.")}`,
    },
    expectedRevision: 1,
  });
  const revised = await operations.ask("claim", { project, id: conclusion.id });
  expect(revised.state).toBe("recheck");
  const quotes = await Promise.all(
    quotesOf(revised).map((quote) => findAgain(operations, project, quote)),
  );
  expect(quotes).toMatchObject([
    { excerpt: NOTICE, state: "moved", revision: 2, firstLine: 4 },
    { excerpt: SUPPORT, state: "changed", revision: 1, firstLine: 4 },
  ]);

  const accept = (cited: readonly Quote[]) =>
    operations.command(METHODS.acceptClaim, {
      ...conclusion,
      expectedRevision: 1,
      citations: cited.map(citationOf),
    });
  await expect(accept(quotes)).rejects.toSatisfy(
    (error) => refusalCode(error) === "revision_conflict",
  );
  await accept(quotes.slice(0, 1));
  const review = await operations.ask("review", { project });
  expect(review.claims).toMatchObject([{ id: conclusion.id, revision: 2, state: "current" }]);
  expect(review.works).toEqual([]);
  expect(review.unread).toBe(0);
  await expect(
    operations.ask("claim", { project, id: conclusion.id, revision: 1 }),
  ).resolves.toMatchObject({
    revision: 1,
    superseded: true,
    state: "recheck",
  });
});

it("distinguishes matching material titles without changing the documents", async () => {
  const { operations, project } = await openResearch("Orders");
  const title = "Packing list";
  const lists = () => readLists(operations, project, "en", new AbortController().signal);
  const first = "orders-a-west";
  const second = "orders-b-east";
  for (const id of [first, second]) {
    await operations.command(METHODS.importText, {
      content: { id, project, title, source: title, text: `Shipping order ${id}` },
      expectedRevision: 0,
    });
  }
  const { materials } = await lists();
  expect(materials).toMatchObject([
    { id: first, title, displayTitle: "Packing list · orders-a" },
    { id: second, title, displayTitle: "Packing list · orders-b" },
  ]);
  const { document, text } = await operations.ask("material", {
    project,
    id: materials[1]!.id,
    page: 1,
  });
  expect(document.title).toBe(title);
  expect(text).toBe(`Shipping order ${second}`);
  await operations.command(METHODS.remove, { id: second, expectedRevision: document.revision });
  expect((await lists()).materials).toMatchObject([{ id: first, title, displayTitle: title }]);
});

it("rejects replacing, moving or deleting a material from a superseded revision", async () => {
  const { operations, project } = await openResearch("Shipping");
  const { id: targetProject } = await fixture.client.projects.create({ name: "Archive" });
  const id = "packing-list";
  const content = { id, project, title: "Packing list", source: "packing.md" };
  await operations.command(METHODS.importText, {
    content: { ...content, text: "Count cartons." },
    expectedRevision: 0,
  });
  const read = () => operations.ask("material", { project, id, page: 1 });
  const { document } = await read();
  const expectedRevision = document.revision;
  const revised = { ...content, title: "Inventory", text: "Count individual items." };
  await operations.command(METHODS.importText, { content: revised, expectedRevision });

  const conflict = (error: unknown) => refusalCode(error) === "revision_conflict";
  await expect(
    operations.command(METHODS.importText, {
      content: { ...content, text: "Count pallets." },
      expectedRevision,
    }),
  ).rejects.toSatisfy(conflict);
  await expect(
    operations.command(METHODS.move, { id, project, targetProject, expectedRevision }),
  ).rejects.toSatisfy(conflict);
  await expect(operations.command(METHODS.remove, { id, expectedRevision })).rejects.toSatisfy(
    conflict,
  );
  await expect(read()).resolves.toMatchObject({
    document: { id, revision: 2, title: revised.title, project },
    text: revised.text,
  });
  await expect(operations.ask("materials", { project: targetProject })).resolves.toEqual([]);
});
