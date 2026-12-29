import {
  type Discovered,
  type ManagedSkill,
  type Page,
  PROBLEM_RECOVERY,
  type Publication,
  type ReviewSkillRequest,
  type SetSkillStateRequest,
  type Skill,
  type SkillDetail,
  type SkillDetailRequest,
  type SkillProposal,
  type SkillScope,
  type SkillState,
} from "@flame/runtime-client/wire";
import { VISUAL_WORKSPACE_ID, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

// What the first command meets: a decision or an edit made elsewhere, a connection
// that closes before the answer, or a file that no longer takes the approved text.
// The last two are not about commands: the Runtime cannot use some of the files,
// and cannot read the personal library.
const VISUAL_SKILL_STATES = ["changed", "lost", "unpublished", "issues", "unread"] as const;
export type VisualSkillState = (typeof VISUAL_SKILL_STATES)[number];

export const isVisualSkillState = (value: string | null): value is VisualSkillState =>
  VISUAL_SKILL_STATES.includes(value as VisualSkillState);

interface Kept extends SkillDetail {
  state: SkillState;
}

const BOUNDARIES = [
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
].join("\n");

const RELEASE = { installationId: "66666666-6666-4666-8666-666666666666", release: "c".repeat(64) };

function skill(
  scope: SkillScope,
  name: string,
  description: string,
  instructions: string,
  state: SkillState = "active",
): Kept {
  const folder = {
    repository: `${VISUAL_WORKSPACE_PATH}/.flame/skills`,
    user: `/Users/visual/.flame/${state === "active" ? "skills" : "skills-archive"}`,
    installation: `/Users/visual/.flame/plugins/${RELEASE.release.slice(0, 12)}/skills`,
  }[scope];
  return {
    id: `${scope}:${name}`,
    ...(scope === "installation" ? { release: RELEASE } : { rootId: `${scope}-root` }),
    version: `${name}@1`,
    name,
    description,
    scope,
    path: `${folder}/${name}/SKILL.md`,
    digest: "1".repeat(64),
    instructions,
    state,
  };
}

const RECORDED: readonly Kept[] = [
  skill(
    "user",
    "risk-first-review",
    "Review the riskiest change first.",
    "Start from the riskiest hunk.",
  ),
  skill(
    "repository",
    "runtime-boundaries",
    "Keep durable decisions with their Runtime owner.",
    BOUNDARIES,
  ),
  skill(
    "installation",
    "write-release-notes",
    "Turn the merged changes of a release into notes for its readers. Use it when a release is being prepared, or when someone asks what changed since the last one.",
    "List what readers can do now that they could not do before.",
  ),
  skill("user", "old-format-notes", "Retained personal notes.", "Keep the notes.", "archived"),
];

const LONG: readonly Kept[] = Array.from({ length: 80 }, (_, offset) => {
  const index = offset + 1;
  const number = String(index).padStart(3, "0");
  return index % 2 === 1
    ? skill(
        "repository",
        `runtime-review-${number}`,
        `Review Runtime ownership boundary ${index}.`,
        BOUNDARIES,
      )
    : skill(
        "user",
        `workspace-review-${number}`,
        `Review workspace projection ${index}.`,
        BOUNDARIES,
        index % 10 === 0 ? "archived" : "active",
      );
});

const proposal = (
  number: number,
  about: Pick<
    SkillProposal,
    "name" | "description" | "instructions" | "scope" | "origin" | "revises"
  >,
): SkillProposal => ({
  id: `proposal_${number}`,
  version: `v${number}`,
  digest: String(number).repeat(64),
  status: "open",
  workspaceId: VISUAL_WORKSPACE_ID,
  author: {
    installationId: "55555555-5555-4555-8555-555555555555",
    contributionId: "skills-provider",
    contractDigest: "b".repeat(64),
  },
  sourceSessionId: VISUAL_SESSION_ID,
  ...about,
});

const PROPOSED: readonly SkillProposal[] = [
  proposal(3, {
    name: "risk-first-review",
    description: "Review the riskiest change first, then what depends on it.",
    scope: "user",
    origin: "mined",
    revises: true,
    instructions: [
      "Start from the riskiest hunk.",
      "",
      "Then read every caller of what it changed. A finding names the changed line and the command output that shows the fault.",
    ].join("\n"),
  }),
  proposal(4, {
    name: "release-notes",
    description: "Summarize verified product behavior.",
    scope: "repository",
    origin: "requested",
    revises: false,
    instructions: "Describe the final behavior and its verification.",
  }),
];

const summary = ({
  id,
  rootId,
  release,
  version,
  name,
  description,
  scope,
}: SkillDetail): Skill => ({
  id,
  rootId,
  release,
  version,
  name,
  description,
  scope,
});

const managed = ({ id, rootId, version, name, description, state }: Kept): ManagedSkill => ({
  id,
  rootId: rootId!,
  version,
  name,
  description,
  state,
});

const refuse = (code: "source_changed" | "proposal_changed", message: string): never => {
  throw new VisualRefusal(code, message, true);
};

export class VisualSkills {
  #skills: Kept[];
  #proposals = structuredClone([...PROPOSED]);
  #state: VisualSkillState | undefined;

  constructor(
    { long = false, state }: { long?: boolean; state?: VisualSkillState },
    private readonly changed: () => void,
  ) {
    this.#skills = structuredClone([...(long ? LONG : RECORDED)]);
    this.#state = state;
  }

  discover(): Discovered {
    return {
      items: this.#skills.filter(({ state }) => state === "active").map(summary),
      diagnostics:
        this.#state === "issues"
          ? [
              {
                name: "draft-checklist",
                detail:
                  "Invalid SKILL.md; provide a regular document with valid frontmatter and the selected bundle's name.",
              },
              {
                name: "write-release-notes",
                detail:
                  "Multiple installations supply this Skill; disable a package copy or provide an explicit repository/user override.",
              },
            ]
          : [],
    };
  }

  get({ skillId, version }: SkillDetailRequest): SkillDetail {
    const found = this.#skills.find((other) => other.id === skillId && other.version === version);
    if (!found) return refuse("source_changed", "The Skill changed since it was listed.");
    const { state: _, ...document } = found;
    return structuredClone(document);
  }

  library(): Page<ManagedSkill> {
    if (this.#state === "unread") {
      throw new VisualRefusal("internal", "The personal library could not be read.");
    }
    return { items: this.#skills.filter(({ scope }) => scope === "user").map(managed) };
  }

  proposals(): Page<SkillProposal> {
    return { items: structuredClone(this.#proposals) };
  }

  setState({ skillId, version, state }: SetSkillStateRequest): ManagedSkill {
    return this.#command((mishap) => {
      const found = this.#skills.find(({ id }) => id === skillId);
      if (found && mishap === "changed") {
        this.#replace(found, { description: `${found.description} Edited elsewhere.` });
      }
      const current = this.#skills.find(({ id }) => id === skillId);
      if (current?.version !== version) {
        return refuse("source_changed", "The Skill changed since it was listed.");
      }
      return managed(this.#replace(current, { state }));
    });
  }

  review({ proposalId, version, digest, decision }: ReviewSkillRequest): Publication {
    return this.#command((mishap) => {
      const found = this.#proposals.find(
        (other) => other.id === proposalId && other.version === version && other.digest === digest,
      );
      this.#proposals = this.#proposals.filter((other) => other !== found);
      if (!found || mishap === "changed") {
        return refuse("proposal_changed", "The proposal changed since it was listed.");
      }
      const published = decision === "approve" && mishap !== "unpublished";
      if (published) {
        const { scope, name, description, instructions } = found;
        const current = this.#skills.find(({ id }) => id === `${scope}:${name}`);
        if (current) {
          this.#replace(current, { description, instructions });
        } else {
          this.#skills.push(skill(scope, name, description, instructions));
        }
      }
      return {
        proposalId,
        version: "decided",
        decision: decision === "approve" ? "approved" : "rejected",
        state: decision === "reject" ? "notRequired" : published ? "published" : "failed",
        ...(decision === "approve" &&
          !published && {
            problem: {
              code: "proposal_changed",
              recovery: PROBLEM_RECOVERY.proposal_changed,
              message: "The approved document could not be published at its reviewed target.",
            },
          }),
      };
    });
  }

  #command<T>(run: (mishap: VisualSkillState | undefined) => T): T {
    const mishap = this.#state;
    if (mishap !== "issues" && mishap !== "unread") this.#state = undefined;
    try {
      const value = run(mishap);
      if (mishap === "lost") throw new VisualLostReply(value);
      return value;
    } finally {
      this.changed();
    }
  }

  #replace(current: Kept, change: Partial<Kept>): Kept {
    const [name, version] = current.version.split("@");
    const next = { ...current, ...change, version: `${name}@${Number(version) + 1}` };
    this.#skills = this.#skills.map((other) => (other === current ? next : other));
    return next;
  }
}
