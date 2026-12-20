import {
  type ManagedSkill,
  type Page,
  type SkillDetail,
  type Discovered,
  type SkillProposal,
} from "@flame/runtime-client/wire";
import { VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { VISUAL_WORKSPACE_ID, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
export const VISUAL_SKILL_DOCUMENTS: SkillDetail[] = [
  {
    id: "risk",
    rootId: "user-root",
    version: "v1",
    name: "risk-first-review",
    description: "Review the riskiest change first.",
    scope: "user",
    path: "/Users/visual/.flame/skills/risk-first-review/SKILL.md",
    digest: "1".repeat(64),
    instructions: "Start from the riskiest hunk.",
  },
  {
    id: "boundaries",
    rootId: "repository-root",
    version: "v2",
    name: "runtime-boundaries",
    description: "Keep durable decisions with their Runtime owner.",
    scope: "repository",
    path: "/Users/visual/scope/.flame/skills/runtime-boundaries/SKILL.md",
    digest: "2".repeat(64),
    instructions: [
      "Trace each fact to its semantic owner before editing.",
      "",
      "1. Name the owner first. Session, Run, Goal and Plan belong to Runtime; the CLI and Desktop only project them. 在修改任何状态之前，先说明哪一个模块拥有这个事实，以及其他表示只是投影、缓存还是渲染。",
      "2. Read the declared contract against its implementation. A handled failure whose only report is a tracing span reaches nobody. 如果错误只写进了追踪记录，用户和调用方都看不到它，这本身就是一个缺陷。",
      "3. Keep one transition path. When two representations can both advance the same fact, repair the ownership instead of adding an arbitration rule. 不要用“哪个值优先”的规则掩盖双重所有权。",
      "",
      "Verification:",
      "- Exercise the public binding or protocol, not a private helper.",
      "- Cover restart and recovery when the change touches persisted state. 涉及持久化数据时，同时验证重启与恢复路径。",
      "- Report passed, failed and not-run checks separately; 不要把未运行的检查写成已通过。",
    ].join("\n"),
  },
];

export const VISUAL_LONG_SKILL_DOCUMENTS: SkillDetail[] = Array.from(
  { length: 80 },
  (_, offset) => {
    const index = offset + 1;
    const project = index % 2 === 1;
    const name = `${project ? "runtime" : "workspace"}-review-${String(index).padStart(3, "0")}`;
    return {
      id: name,
      rootId: project ? "repository-root" : "user-root",
      version: String(index),
      name,
      description: project
        ? `Review Runtime ownership boundary ${index}.`
        : `Review workspace projection ${index}.`,
      scope: project ? "repository" : "user",
      path: project
        ? `${VISUAL_WORKSPACE_PATH}/.flame/skills/${name}/SKILL.md`
        : `/Users/visual/.flame/skills/${name}/SKILL.md`,
      digest: index.toString(16).padStart(64, "0"),
      instructions: VISUAL_SKILL_DOCUMENTS[1]!.instructions,
    };
  },
);

export function visualSkillDiscovery(documents: readonly SkillDetail[]): Discovered {
  return {
    items: documents.map(({ id, rootId, release, version, name, description, scope }) => ({
      id,
      rootId,
      release,
      version,
      name,
      description,
      scope,
    })),
    diagnostics: [],
  };
}

const provider = {
  installationId: "skills",
  release: "a".repeat(64),
  contract: "flame.skill-learning.v2",
  contractDigest: "b".repeat(64),
  contributionId: "skill-learning",
};
export const VISUAL_SKILL_LIBRARY: Page<ManagedSkill> = {
  items: [
    {
      name: "risk-first-review",
      description: "Review the riskiest change first.",
      state: "active",
      provider,
      scope: "user",
      id: "risk",
      rootId: "user-root",
      version: "v1",
    },
    {
      name: "old-format-notes",
      description: "Retained personal notes.",
      state: "archived",
      provider,
      scope: "user",
      id: "notes",
      rootId: "user-root",
      version: "v2",
    },
  ],
};

export const VISUAL_SKILL_PROPOSALS: Page<SkillProposal> = {
  items: [
    {
      name: "risk-first-review",
      description: "Proposed review instructions.",
      scope: "repository",
      origin: "requested",
      revises: true,
      id: "proposal_3",
      version: "v3",
      digest: "3".repeat(64),
      status: "open",
      workspaceId: VISUAL_WORKSPACE_ID,
      author: provider,
      sourceSessionId: VISUAL_SESSION_ID,
      instructions: "Start from the riskiest hunk.",
    },
    {
      name: "release-notes",
      description: "Summarize verified product behavior.",
      scope: "repository",
      origin: "mined",
      revises: false,
      id: "proposal_4",
      version: "v4",
      digest: "4".repeat(64),
      status: "open",
      workspaceId: VISUAL_WORKSPACE_ID,
      author: provider,
      sourceSessionId: VISUAL_SESSION_ID,
      instructions: "Describe the final behavior and its verification.",
    },
  ],
};
