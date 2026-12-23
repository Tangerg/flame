import { installationTarget } from "@/features/plugins/adapters/packages";
import { mkdir, readFile, rename, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { RpcError, asSessionId } from "@flame/runtime-client";
import {
  awaitRun,
  managedSkillTarget,
  nextInvalidation,
  watchCatalog,
  runKey,
} from "./observation";
import { managedSkillName, useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: managed skills", () => {
  const fixture = useRuntimeFixture("managed-skills", { packages: ["providers", "skills"] });

  it("keeps published files after changing the proposal author, disabling both installations and restarting", async () => {
    const { bindings, skills, sessions, runs, plugins } = fixture.client;
    const { workspaceId } = fixture;
    const first = await fixture.packageNamed("flame.skills");
    const { card } = await sessions.create({ workspaceId, title: "Managed skill" });
    const run = await runs.start({
      target: await fixture.startTarget(asSessionId(card.session.id)),
      input: [{ kind: "text", text: "E2E_SKILL_PROPOSAL_USER save this workflow." }],
    });
    await awaitRun(fixture.client, run);
    const [proposal] = await skills.proposals({ workspaceId, status: "open" }).autoPagingToArray();
    if (!proposal || proposal.author.installationId !== first.id)
      throw new Error("Missing original user proposal");
    const { author, name, version, digest, id: proposalId } = proposal;
    const review = skills.review({
      workspaceId,
      proposalId,
      author,
      version,
      digest,
      decision: "approve",
    });
    const publication = await review;
    expect(publication).toMatchObject({
      state: "published",
      effects: [{ state: "confirmed", source: author }],
    });
    const original = await skills.library().autoPagingToArray();
    const target = await managedSkillTarget(fixture.client, name);

    const role = "flame.skill-learning.v2";
    const catalog = await plugins.catalog({ catalogId: "distribution" }).autoPagingToArray();
    const entry = catalog.find((candidate) => candidate.name === first.selected.name);
    if (!entry?.trusted) throw new Error("Missing trusted skill release");
    const canPropose = async () =>
      (await fixture.client.tools.list({ workspaceId }).autoPagingToArray()).some(
        (tool) => tool.name === "propose_skill" && tool.available,
      );
    expect(await canPropose()).toBe(true);
    await plugins.setEnabled({ ...installationTarget(first), enabled: false });
    expect(await canPropose()).toBe(false);
    await expect(bindings.roles({ role })).resolves.toMatchObject({
      items: [
        {
          choice: {
            installationId: author.installationId,
            contributionId: author.contributionId,
            contractDigest: author.contractDigest,
          },
          availability: "disabled",
          resolved: null,
          candidates: [],
        },
      ],
    });
    await expect(
      fixture.client.commands.get({ key: review.idempotencyKey }),
    ).resolves.toMatchObject({
      state: "accepted",
      decision: { state: "done", value: publication },
    });
    await expect(fixture.client.runs.get(runKey(run))).resolves.toMatchObject({
      run: { id: run.runId, status: "finished" },
    });
    const { catalogId, entryId, sha256 } = entry;
    const second = await plugins.install({
      source: { kind: "catalog", catalogId, entryId, sha256 },
    });
    const enabled = await plugins.setEnabled({ ...installationTarget(second), enabled: true });
    const [choice] = await bindings.roles({ role }).autoPagingToArray();
    const next = choice?.candidates.find((candidate) => candidate.installationId === second.id);
    if (!choice || !next) throw new Error("Missing second proposal author");
    const selected = await bindings.choose({ role, version: choice.version, selected: next });
    expect(selected.resolved).toEqual(next);
    expect(await canPropose()).toBe(true);
    await expect(skills.proposals({ workspaceId, status: "approved" })).resolves.toMatchObject({
      items: [],
    });
    await expect(skills.library().autoPagingToArray()).resolves.toEqual(original);

    await bindings.choose({ role, version: selected.version, selected: null });
    await plugins.setEnabled({ ...installationTarget(enabled), enabled: false });
    await expect(skills.library().autoPagingToArray()).resolves.toEqual(original);
    await expect(skills.setState({ ...target, state: "active" })).rejects.toMatchObject({
      data: { code: "invalid_params" },
    });
    await skills.setState({ ...target, state: "archived" });
    const archived = await managedSkillTarget(fixture.client, name);
    expect(archived.skillId).toBe(target.skillId);
    expect(archived.version).not.toBe(target.version);

    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess();
    const client = fixture.client;
    expect(await canPropose()).toBe(false);
    await expect(client.bindings.roles({ role })).resolves.toMatchObject({
      items: [{ choice: null, resolved: null, availability: "unselected" }],
    });
    expect(await managedSkillTarget(client, name)).toEqual(archived);
    await client.skills.setState({ ...archived, state: "active" });
    await expect(client.skills.library().autoPagingToArray()).resolves.toEqual(original);
  }, 30_000);
});

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: skills", () => {
  const fixture = useRuntimeFixture("skills", { packages: ["filewatch", "providers", "skills"] });

  it("reconciles skill archive and restore through the skills topic", async () => {
    const workspaceId = await fixture.resolveWorkspaceId(fixture.root);
    await expect(fixture.client.skills.library()).resolves.toMatchObject({
      items: [expect.objectContaining({ name: managedSkillName, state: "active" })],
    });
    const discoveredSkills = (await fixture.client.skills.discover({ workspaceId })).items;
    expect(discoveredSkills).toContainEqual(
      expect.objectContaining({ name: managedSkillName, scope: "user" }),
    );
    const chosen = discoveredSkills.find((skill) => skill.name === managedSkillName)!;
    const captured = { workspaceId, skillId: chosen.id, version: chosen.version };
    await expect(fixture.client.skills.get(captured)).resolves.toMatchObject({
      id: chosen.id,
      version: chosen.version,
      digest: expect.stringMatching(/^[a-f0-9]{64}$/),
    });
    const retainedSkills = discoveredSkills.filter(
      (skill) => !(skill.scope === "user" && skill.name === managedSkillName),
    );

    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "skills", workspaceId }],
    });

    await fixture.client.skills.setState({
      ...(await managedSkillTarget(fixture.client, managedSkillName)),
      state: "archived",
    });
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });
    await expect(fixture.client.skills.library()).resolves.toMatchObject({
      items: [expect.objectContaining({ name: managedSkillName, state: "archived" })],
    });
    await expect(fixture.client.skills.discover({ workspaceId })).resolves.toMatchObject({
      items: retainedSkills,
    });
    await expect(fixture.client.skills.get(captured)).rejects.toMatchObject({
      data: { code: "source_changed" },
    });

    await fixture.client.skills.setState({
      ...(await managedSkillTarget(fixture.client, managedSkillName)),
      state: "active",
    });
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });
    await expect(fixture.client.skills.library()).resolves.toMatchObject({
      items: [expect.objectContaining({ name: managedSkillName, state: "active" })],
    });
    await expect(fixture.client.skills.discover({ workspaceId })).resolves.toMatchObject({
      items: discoveredSkills,
    });

    const projectSkillName = "external-project-skill";
    const projectSkillDirectory = join(fixture.root, ".flame", "skills", projectSkillName);
    await mkdir(projectSkillDirectory, { recursive: true });
    await writeFile(
      join(projectSkillDirectory, "SKILL.md"),
      `---\nname: ${projectSkillName}\ndescription: Observe an externally authored project Skill.\n---\n\nUse the project workflow.\n`,
    );
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });
    await expect(fixture.client.skills.discover({ workspaceId })).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({ name: projectSkillName, scope: "repository" }),
      ]),
    });

    const userSkillName = "external-user-skill";
    const userSkillDirectory = join(fixture.runtimeStore, "skills", userSkillName);
    await mkdir(userSkillDirectory, { recursive: true });
    await writeFile(
      join(userSkillDirectory, "SKILL.md"),
      `---\nname: ${userSkillName}\ndescription: Observe an externally authored user Skill.\n---\n\nUse the user workflow.\n`,
    );
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });
    await expect(fixture.client.skills.library()).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({ name: userSkillName, state: "active" }),
      ]),
    });
  }, 30_000);

  it("refreshes the personal library when an editor changes an archived skill", async () => {
    await fixture.client.skills.setState({
      ...(await managedSkillTarget(fixture.client, managedSkillName)),
      state: "archived",
    });
    const path = join(fixture.runtimeStore, "skills", "_archive", managedSkillName, "SKILL.md");
    const original = await readFile(path, "utf8");
    try {
      const { events } = await watchCatalog(fixture.client, { topics: [{ name: "skills" }] });
      const description = "Update the archived workflow from an external editor.";
      await writeFile(
        path,
        `---\nname: ${managedSkillName}\ndescription: ${description}\n---\n\nUse the revised workflow.\n`,
      );
      const { items } = await fixture.client.skills.library();
      expect(items).toContainEqual(
        expect.objectContaining({ name: managedSkillName, description, state: "archived" }),
      );
      await nextInvalidation(events, "skills");
    } finally {
      await writeFile(path, original);
      await fixture.client.skills.setState({
        ...(await managedSkillTarget(fixture.client, managedSkillName)),
        state: "active",
      });
    }
  }, 30_000);

  it("refreshes the project library when an intermediate symlink selects another source", async () => {
    const root = join(fixture.root, "linked-skills");
    for (const side of ["before", "after"]) {
      const name = `${side}-skill`;
      const directory = join(root, side, "library", name);
      await mkdir(directory, { recursive: true });
      await writeFile(
        join(directory, "SKILL.md"),
        `---\nname: ${name}\ndescription: Project review.\n---\n\nReview the project.\n`,
      );
    }
    const selectors = join(root, "selectors");
    await mkdir(selectors);
    await mkdir(join(root, ".flame"));
    await symlink("../selectors/current/library", join(root, ".flame", "skills"), "dir");
    await symlink("../before", join(selectors, "current"), "dir");
    await symlink("../after", join(selectors, "next"), "dir");

    const { events } = await watchCatalog(fixture.client, {
      topics: [{ name: "skills", workspaceId: await fixture.resolveWorkspaceId(root) }],
    });
    const workspaceId = await fixture.resolveWorkspaceId(root);
    const projectNames = async () =>
      (await fixture.client.skills.discover({ workspaceId })).items
        .filter(({ scope }) => scope === "repository")
        .map(({ name }) => name);
    await expect(projectNames()).resolves.toEqual(["before-skill"]);

    const changed = nextInvalidation(events, "skills");
    await rename(join(selectors, "next"), join(selectors, "current"));
    await changed;
    await expect(projectNames()).resolves.toEqual(["after-skill"]);
  }, 30_000);

  it("keeps project skill precedence when the personal library changes", async () => {
    const workspaceRoot = join(fixture.root, "skill-precedence");
    const skillDirectory = join(workspaceRoot, ".flame", "skills", managedSkillName);
    await mkdir(skillDirectory, { recursive: true });
    await writeFile(
      join(skillDirectory, "SKILL.md"),
      `---\nname: ${managedSkillName}\ndescription: Project-owned review.\n---\n\nFollow the project review process.\n`,
    );
    const workspaceId = await fixture.resolveWorkspaceId(workspaceRoot);
    const projectSkill = {
      name: managedSkillName,
      description: "Project-owned review.",
      scope: "repository",
    };
    try {
      await fixture.client.skills.setState({
        ...(await managedSkillTarget(fixture.client, managedSkillName)),
        state: "archived",
      });
      expect((await fixture.client.skills.discover({ workspaceId })).items).toContainEqual(
        expect.objectContaining(projectSkill),
      );
      await fixture.client.skills.setState({
        ...(await managedSkillTarget(fixture.client, managedSkillName)),
        state: "active",
      });
      expect((await fixture.client.skills.discover({ workspaceId })).items).toContainEqual(
        expect.objectContaining(projectSkill),
      );
    } finally {
      const managed = (await fixture.client.skills.library()).items.find(
        (skill) => skill.name === managedSkillName,
      );
      if (managed?.state === "archived") {
        await fixture.client.skills.setState({
          ...(await managedSkillTarget(fixture.client, managedSkillName)),
          state: "active",
        });
      }
    }
  }, 30_000);

  it("reviews project and user skill proposals produced by a real run tool", async () => {
    const workspaceRoot = join(fixture.root, "workspace-skill-proposals");
    await mkdir(workspaceRoot);
    const workspaceId = await fixture.resolveWorkspaceId(workspaceRoot);
    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "skills" }],
    });

    const projectSession = await fixture.client.sessions.create({
      workspaceId,
      title: "HTTP project Skill proposal",
    });
    const projectRun = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(projectSession.card.session.id)),
      input: [{ kind: "text", text: "E2E_SKILL_PROPOSAL_PROJECT save this workflow." }],
    });
    await awaitRun(fixture.client, projectRun);
    const { items: committed } = await fixture.client.items.list(runKey(projectRun));
    expect(committed).toContainEqual(
      expect.objectContaining({
        kind: "tool",
        state: "settled",
        body: expect.objectContaining({
          type: "tool",
          tool: expect.objectContaining({ name: "propose_skill" }),
        }),
      }),
    );
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });

    const projectProposals = await fixture.client.skills.proposals({ workspaceId, status: "open" });
    expect(projectProposals.items).toEqual([
      expect.objectContaining({
        name: "e2e-project-proposal",
        scope: "repository",
        origin: "requested",
        sourceSessionId: projectSession.card.session.id,
        description: "Preserve the project-side HTTP E2E workflow.",
        instructions: "Run the project-side HTTP E2E workflow and report its result.",
        version: expect.stringMatching(/^[a-f0-9]+$/),
      }),
    ]);
    const projectProposal = projectProposals.items[0];
    if (!projectProposal) throw new Error("project proposal disappeared before review");

    const projectRef = {
      workspaceId,
      proposalId: projectProposal.id,
      author: projectProposal.author,
      version: projectProposal.version,
      digest: projectProposal.digest,
      decision: "approve" as const,
    };
    await expect(
      fixture.client.skills.review({ ...projectRef, digest: "0".repeat(64) }),
    ).rejects.toMatchObject({ data: { code: "proposal_changed" } });
    const publication = await fixture.client.skills.review(projectRef);
    expect(publication).toMatchObject({
      proposalId: projectProposal.id,
      state: "published",
      decision: "approved",
      effects: [{ state: "confirmed", source: projectProposal.author }],
    });
    await expect(
      fixture.client.skills.proposals({ workspaceId, status: "approved" }),
    ).resolves.toMatchObject({
      items: [{ id: projectProposal.id, version: publication.version, status: "approved" }],
    });
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });
    await expect(
      fixture.client.skills.proposals({ workspaceId, status: "open" }),
    ).resolves.toMatchObject({ items: [] });
    await expect(fixture.client.skills.discover({ workspaceId })).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({ name: projectProposal.name, scope: "repository" }),
      ]),
    });
    await expect(
      readFile(join(workspaceRoot, ".flame", "skills", projectProposal.name, "SKILL.md"), "utf8"),
    ).resolves.toContain(projectProposal.instructions);
    await expect(fixture.client.skills.review(projectRef)).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "proposal_changed",
    );

    const userSession = await fixture.client.sessions.create({
      workspaceId,
      title: "HTTP user Skill proposal",
    });
    const userRun = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(userSession.card.session.id)),
      input: [{ kind: "text", text: "E2E_SKILL_PROPOSAL_USER save this workflow." }],
    });
    await awaitRun(fixture.client, userRun);
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });
    const userProposal = (
      await fixture.client.skills.proposals({ workspaceId, status: "open" })
    ).items.find((proposal) => proposal.name === "e2e-user-proposal");
    if (!userProposal) throw new Error("user proposal disappeared before review");
    expect(userProposal).toMatchObject({
      scope: "user",
      origin: "requested",
      sourceSessionId: userSession.card.session.id,
    });

    await expect(
      fixture.client.skills.review({
        workspaceId,
        proposalId: userProposal.id,
        version: userProposal.version,
        digest: userProposal.digest,
        author: userProposal.author,
        decision: "reject",
      }),
    ).resolves.toMatchObject({ decision: "rejected", state: "notRequired", effects: [] });
    await expect(
      fixture.client.skills.proposals({ workspaceId, status: "rejected" }),
    ).resolves.toMatchObject({ items: [{ id: userProposal.id, status: "rejected" }] });
    await expect(nextInvalidation(runtimeEvents, "skills")).resolves.toMatchObject({
      topic: { name: "skills" },
    });
    await expect(
      fixture.client.skills.proposals({ workspaceId, status: "open" }),
    ).resolves.toMatchObject({ items: [] });
    expect(
      (await fixture.client.skills.library()).items.some(
        (skill) => skill.name === userProposal.name,
      ),
    ).toBe(false);
  }, 30_000);
});
