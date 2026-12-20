import { mkdir, readFile, rename, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { RpcError, asSessionId } from "@flame/runtime-client";
import {
  collectRunEvents,
  nextRuntimeEvent,
  originalOpeningEvents,
  watchRuntimeEvents,
} from "./observation";
import { managedSkillName, useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: skills", () => {
  const fixture = useRuntimeFixture("skills", { packages: ["filewatch", "providers", "skills"] });

  it("reconciles skill archive and restore through skills.changed", async () => {
    const workspace = fixture.client.workspace({ path: fixture.root });
    await expect(fixture.client.skills.listLibrary()).resolves.toMatchObject({
      items: [expect.objectContaining({ name: managedSkillName, lifecycle: "active" })],
    });
    const discoveredSkills = (await workspace.skills.listDiscovered()).skills;
    expect(discoveredSkills).toContainEqual(
      expect.objectContaining({ name: managedSkillName, scope: "user" }),
    );
    const retainedSkills = discoveredSkills.filter(
      (skill) => !(skill.scope === "user" && skill.name === managedSkillName),
    );

    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["skills.changed", "files.changed"],
      watches: [{ watchId: "skills-authored", workspace: { path: fixture.root } }],
    });

    await fixture.client.skills.archive(managedSkillName);
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });
    await expect(fixture.client.skills.listLibrary()).resolves.toMatchObject({
      items: [expect.objectContaining({ name: managedSkillName, lifecycle: "archived" })],
    });
    await expect(workspace.skills.listDiscovered()).resolves.toMatchObject({
      skills: retainedSkills,
    });

    await fixture.client.skills.restore(managedSkillName);
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });
    await expect(fixture.client.skills.listLibrary()).resolves.toMatchObject({
      items: [expect.objectContaining({ name: managedSkillName, lifecycle: "active" })],
    });
    await expect(workspace.skills.listDiscovered()).resolves.toMatchObject({
      skills: discoveredSkills,
    });

    const projectSkillName = "external-project-skill";
    const projectSkillDirectory = join(fixture.root, ".flame", "skills", projectSkillName);
    await mkdir(projectSkillDirectory, { recursive: true });
    await writeFile(
      join(projectSkillDirectory, "SKILL.md"),
      `---\nname: ${projectSkillName}\ndescription: Observe an externally authored project Skill.\n---\n\nUse the project workflow.\n`,
    );
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });
    await expect(workspace.skills.listDiscovered()).resolves.toMatchObject({
      skills: expect.arrayContaining([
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
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });
    await expect(fixture.client.skills.listLibrary()).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({ name: userSkillName, lifecycle: "active" }),
      ]),
    });
  }, 30_000);

  it("refreshes the personal library when an editor changes an archived skill", async () => {
    await fixture.client.skills.archive(managedSkillName);
    const path = join(fixture.runtimeStore, "skills", "_archive", managedSkillName, "SKILL.md");
    const original = await readFile(path, "utf8");
    try {
      const { events } = await watchRuntimeEvents(fixture.client, { topics: ["skills.changed"] });
      const description = "Update the archived workflow from an external editor.";
      await writeFile(
        path,
        `---\nname: ${managedSkillName}\ndescription: ${description}\n---\n\nUse the revised workflow.\n`,
      );
      const { items } = await fixture.client.skills.listLibrary();
      expect(items).toContainEqual(
        expect.objectContaining({ name: managedSkillName, description, lifecycle: "archived" }),
      );
      await nextRuntimeEvent(events, "skills.changed");
    } finally {
      await writeFile(path, original);
      await fixture.client.skills.restore(managedSkillName);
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

    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed", "skills.changed"],
      watches: [{ watchId: "linked-skills", workspace: { path: root } }],
    });
    const workspace = fixture.client.workspace({ path: root });
    const projectNames = async () =>
      (await workspace.skills.listDiscovered()).skills
        .filter(({ scope }) => scope === "repository")
        .map(({ name }) => name);
    await expect(projectNames()).resolves.toEqual(["before-skill"]);

    const changed = nextRuntimeEvent(events, "skills.changed");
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
    const workspace = fixture.client.workspace({ path: workspaceRoot });
    const projectSkill = {
      name: managedSkillName,
      description: "Project-owned review.",
      scope: "repository",
    };
    try {
      await fixture.client.skills.archive(managedSkillName);
      expect((await workspace.skills.listDiscovered()).skills).toContainEqual(projectSkill);
      await fixture.client.skills.restore(managedSkillName);
      expect((await workspace.skills.listDiscovered()).skills).toContainEqual(projectSkill);
    } finally {
      const managed = (await fixture.client.skills.listLibrary()).items.find(
        (skill) => skill.name === managedSkillName,
      );
      if (managed?.lifecycle === "archived") {
        await fixture.client.skills.restore(managedSkillName);
      }
    }
  }, 30_000);

  it("reviews project and user skill proposals produced by a real run tool", async () => {
    const workspaceRoot = join(fixture.root, "workspace-skill-proposals");
    await mkdir(workspaceRoot);
    const workspace = fixture.client.workspace({ path: workspaceRoot });
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["skills.changed"],
    });

    const projectSession = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(workspaceRoot),
      title: "HTTP project Skill proposal",
    });
    const projectRun = await fixture.client.runs.start({
      sessionId: asSessionId(projectSession.card.session.id),
      input: [{ type: "text", text: "E2E_SKILL_PROPOSAL_PROJECT save this workflow." }],
    });
    const projectEvents = await collectRunEvents(originalOpeningEvents(projectRun));
    expect(projectEvents).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          event: expect.objectContaining({
            type: "item.completed",
            item: expect.objectContaining({
              type: "toolCall",
              tool: expect.objectContaining({ name: "propose_skill" }),
            }),
          }),
        }),
      ]),
    );
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });

    const projectProposals = await workspace.skills.listProposals();
    expect(projectProposals.items).toEqual([
      expect.objectContaining({
        name: "e2e-project-proposal",
        scope: "repository",
        origin: "requested",
        sourceSession: projectSession.card.session.id,
        description: "Preserve the project-side HTTP E2E workflow.",
        instructions: "Run the project-side HTTP E2E workflow and report its result.",
        revision: expect.stringMatching(/^[a-f0-9]+$/),
      }),
    ]);
    const projectProposal = projectProposals.items[0];
    if (!projectProposal) throw new Error("project proposal disappeared before review");
    const projectRef = {
      name: projectProposal.name,
      revision: projectProposal.revision,
      scope: projectProposal.scope,
    };
    await workspace.skills.approveProposal(projectRef);
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });
    await expect(workspace.skills.listProposals()).resolves.toMatchObject({ items: [] });
    await expect(workspace.skills.listDiscovered()).resolves.toMatchObject({
      skills: expect.arrayContaining([
        expect.objectContaining({ name: projectProposal.name, scope: "repository" }),
      ]),
    });
    await expect(
      readFile(join(workspaceRoot, ".flame", "skills", projectProposal.name, "SKILL.md"), "utf8"),
    ).resolves.toContain(projectProposal.instructions);
    await expect(workspace.skills.approveProposal(projectRef)).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "version_conflict",
    );

    const userSession = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(workspaceRoot),
      title: "HTTP user Skill proposal",
    });
    const userRun = await fixture.client.runs.start({
      sessionId: asSessionId(userSession.card.session.id),
      input: [{ type: "text", text: "E2E_SKILL_PROPOSAL_USER save this workflow." }],
    });
    await collectRunEvents(originalOpeningEvents(userRun));
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });
    const userProposal = (await workspace.skills.listProposals()).items.find(
      (proposal) => proposal.name === "e2e-user-proposal",
    );
    if (!userProposal) throw new Error("user proposal disappeared before review");
    expect(userProposal).toMatchObject({
      scope: "user",
      origin: "requested",
      sourceSession: userSession.card.session.id,
    });
    await workspace.skills.rejectProposal({
      name: userProposal.name,
      revision: userProposal.revision,
      scope: userProposal.scope,
    });
    await expect(nextRuntimeEvent(runtimeEvents, "skills.changed")).resolves.toMatchObject({
      type: "skills.changed",
    });
    await expect(workspace.skills.listProposals()).resolves.toMatchObject({ items: [] });
    expect(
      (await fixture.client.skills.listLibrary()).items.some(
        (skill) => skill.name === userProposal.name,
      ),
    ).toBe(false);
  }, 30_000);
});
