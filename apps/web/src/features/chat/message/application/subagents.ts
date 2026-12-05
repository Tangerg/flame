import { type DelegatedRunNarrative } from "@/features/agent/public/conversation";
import { type TranscriptRow, type TurnFacts } from "@/features/agent/public/conversation";
import { type ToolDetail } from "@/features/agent/public/messagePresentation";
import { tupleKey } from "@/lib/tupleKey";

interface SubagentMaterial {
  narrative: DelegatedRunNarrative;
  groupId: string;
  taskLabel?: string;
  facts: TurnFacts;
}

export interface SubagentEntry extends SubagentMaterial {
  subject?: ToolDetail;
  ordinal: number;
  siblingCount: number;
}

function childSubject({ narrative, facts }: SubagentMaterial): ToolDetail | undefined {
  for (const message of narrative.messages.toReversed()) {
    for (const block of message.blocks.toReversed()) {
      if (block.kind === "question" && block.questions.length === 1) {
        const prompt = block.questions[0]?.prompt.trim();
        if (prompt) return { kind: "prose", value: prompt };
      }
      if (block.kind === "tool") {
        const tool = facts.toolCalls[block.itemId];
        if (tool?.runId === narrative.run.id && tool.fnKind === "path" && tool.fn)
          return { kind: "path", value: tool.fn };
      }
    }
  }
  return undefined;
}

export function subagentEntries(rows: readonly TranscriptRow[]): SubagentEntry[] {
  const entries = new Map<string, SubagentMaterial>();
  for (const row of rows) {
    for (const [itemId, siblings] of Object.entries(row.facts.delegatedRuns)) {
      const call = row.facts.toolCalls[itemId];
      const taskLabel = call?.fnKind === "prose" ? call.fn.trim() || undefined : undefined;
      for (const narrative of siblings) {
        const { id, parentRunId } = narrative.run;
        // The heading is shared only within the same parent; each child still owns its run.
        const groupId =
          taskLabel && parentRunId
            ? tupleKey("task", parentRunId, taskLabel)
            : tupleKey("delegation", itemId);
        entries.set(id, { narrative, groupId, taskLabel, facts: row.facts });
      }
    }
  }

  const groups = new Map<string, SubagentMaterial[]>();
  for (const entry of entries.values()) {
    const group = groups.get(entry.groupId);
    if (group) group.push(entry);
    else groups.set(entry.groupId, [entry]);
  }

  return [...groups.values()].flatMap((group) => {
    const subjects = group.map((entry) =>
      group.length > 1 || !entry.taskLabel ? childSubject(entry) : undefined,
    );
    const counts = new Map<string, number>();
    for (const subject of subjects) {
      if (subject) counts.set(subject.value, (counts.get(subject.value) ?? 0) + 1);
    }
    return group.map((entry, index) => {
      const subject = subjects[index];
      return {
        ...entry,
        subject: subject && counts.get(subject.value) === 1 ? subject : undefined,
        ordinal: index + 1,
        siblingCount: group.length,
      };
    });
  });
}
