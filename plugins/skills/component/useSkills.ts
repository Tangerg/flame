import { useState } from "react";
import {
  failureText,
  isErrorType,
  mutationSettlementIsUnknown,
  useContextState,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { MutationPromise } from "@flame/runtime-client";
import type {
  ManagedSkill,
  ReviewSkillRequest,
  Skill,
  SkillIssue,
  SkillProposal,
} from "@flame/runtime-client/wire";

export const SECTIONS = ["available", "proposals", "library"] as const;
export type Section = (typeof SECTIONS)[number];
export type Decision = ReviewSkillRequest["decision"];

/** What is read in the place of the list, and the row it was opened from. */
type Opened = { row: HTMLElement } & (
  { kind: "skill"; record: Skill } | { kind: "proposal"; record: SkillProposal }
);

export interface Listed<T> {
  items?: readonly T[];
  error?: unknown;
}

interface Snapshot {
  /** The connected Runtime does not offer Skills at all. */
  off?: boolean;
  available: Listed<Skill> & { issues?: readonly SkillIssue[] };
  proposals: Listed<SkillProposal>;
  library: Listed<ManagedSkill>;
}

interface Problem {
  title?: string;
  text?: string;
}

/** The last command: what it is about and how far it got, until it succeeds. */
interface Sent {
  id: string;
  decision?: Decision;
  phase: "running" | "unanswered" | "checking" | "refused";
  lookupError?: unknown;
  problem?: Problem;
  /** Asks the Runtime what became of the command. */
  check(): void;
}

function isOff(error: unknown) {
  return (
    isErrorType(error, "capability_unavailable") &&
    error.data.ref?.type === "feature" &&
    error.data.ref.id === "skills"
  );
}

export function useSkills(context: WorkbenchContext, t: Translate) {
  const { runtime, workspace, signal } = context;
  const workspaceId = workspace?.workspaceId;
  const [section, setSection] = useState<Section>(
    workspaceId ? "available" : "library",
  );
  const [opened, setOpened] = useContextState<Opened>(context);
  const [sent, setSent] = useContextState<Sent>(context);
  const [said, setSaid] = useContextState<string>(context);

  // The three lists have different owners, so one can fail while the others stand.
  const reading = useRuntimeSnapshot<Snapshot>(
    context,
    [{ name: "skills", ...(workspaceId && { workspaceId }) }],
    async (signal, previous) => {
      const listed = async <T extends object>(
        last: T | undefined,
        read: () => Promise<T>,
      ) => {
        try {
          return await read();
        } catch (error) {
          if (isOff(error)) throw error;
          return { ...last, error } as T;
        }
      };
      try {
        const [available, proposals, library] = await Promise.all([
          listed(previous?.available, async () => {
            if (!workspaceId) return {};
            const found = runtime.skills.discover({ workspaceId }, signal);
            const { diagnostics: issues } = await found;
            return { items: await found.autoPagingToArray(), issues };
          }),
          listed(previous?.proposals, async () => {
            if (!workspaceId) return {};
            const open = runtime.skills.proposals(
              { workspaceId, status: "open" },
              signal,
            );
            return { items: await open.autoPagingToArray() };
          }),
          listed(previous?.library, async () => ({
            items: await runtime.skills.library({}, signal).autoPagingToArray(),
          })),
        ]);
        return { available, proposals, library };
      } catch (error) {
        if (!isOff(error)) throw error;
        return { off: true, available: {}, proposals: {}, library: {} };
      }
    },
  );
  const lists = reading.value;

  function problemOf(error: unknown): Problem {
    return isErrorType(error, "proposal_changed") ||
      isErrorType(error, "source_changed")
      ? { text: t("refused.changed") }
      : { title: t("change.failed"), text: failureText(error, t) };
  }

  /** `settle` shows what the answer changed, and says what is still wrong with it. */
  async function send<Answer>(
    about: Pick<Sent, "id" | "decision">,
    answer: MutationPromise<Answer>,
    settle: (answer: Answer) => Problem | undefined,
    phase: "running" | "checking" = "running",
  ) {
    const command = {
      ...about,
      check: () =>
        void send(
          about,
          context.track(() => answer.retry({ signal })),
          settle,
          "checking",
        ),
    };
    setSent((current) => ({
      ...command,
      phase,
      lookupError: current?.lookupError,
    }));
    setSaid(undefined);
    try {
      const result = await answer;
      if (signal.aborted) return;
      const problem = settle(result);
      setSent(problem && { ...command, phase: "refused", problem });
    } catch (error) {
      setSent(
        mutationSettlementIsUnknown(error)
          ? { ...command, phase: "unanswered", lookupError: error }
          : { ...command, phase: "refused", problem: problemOf(error) },
      );
    }
  }

  const unanswered = sent?.phase === "unanswered" || sent?.phase === "checking";
  const busy = unanswered || sent?.phase === "running";
  // A refusal stops speaking once its reader has moved on.
  const moveOn = () =>
    setSent((current) => (current?.phase === "refused" ? undefined : current));

  return {
    /** Without one there is only the reader's own library. */
    workspaceId,
    section,
    setSection(next: Section) {
      moveOn();
      setSection(next);
    },
    reading,
    lists,
    opened:
      opened && follow(opened, lists, busy && sent?.id === opened.record.id),
    open(next: Opened) {
      moveOn();
      setOpened(next);
    },
    close() {
      moveOn();
      setOpened(undefined);
    },
    sent,
    said,
    /** No other command can be sent yet. */
    busy,
    /** The last command's result is unknown; it has to be checked before the next. */
    unanswered,
    review(proposal: SkillProposal, decision: Decision) {
      const { id, version, digest, author, name, workspaceId } = proposal;
      moveOn();
      void send(
        { id, decision },
        context.track(() =>
          runtime.skills.review({
            proposalId: id,
            version,
            digest,
            author,
            workspaceId,
            decision,
          }),
        ),
        ({ state }) => {
          reading.adopt(
            (current) =>
              current && {
                ...current,
                proposals: {
                  ...current.proposals,
                  items: current.proposals.items?.filter(
                    (item) => item.id !== id,
                  ),
                },
              },
          );
          setOpened((current) =>
            current?.record.id === id ? undefined : current,
          );
          if (decision === "approve" && state !== "published")
            return { title: t("unpublished", { name }) };
          setSaid(t(`said.${decision}`, { name }));
        },
      );
    },
    move({ id, version, name, state }: ManagedSkill) {
      const next = state === "active" ? "archived" : "active";
      moveOn();
      void send(
        { id },
        context.track(() =>
          runtime.skills.setState({ skillId: id, version, state: next }),
        ),
        (moved) => {
          reading.adopt(
            (current) =>
              current && {
                ...current,
                library: {
                  ...current.library,
                  items: current.library.items?.map((item) =>
                    item.id === id && item.version === version ? moved : item,
                  ),
                },
              },
          );
          setSaid(t(`said.${next}`, { name }));
        },
      );
    },
  };
}

export type SkillsState = ReturnType<typeof useSkills>;

/** What the opened record has become in its list, and whether it has left it. */
function follow(
  opened: Opened,
  lists: Snapshot | undefined,
  /** A command about it is under way, so its absence may be the command's doing. */
  deciding: boolean,
) {
  const items =
    opened.kind === "skill" ? lists?.available.items : lists?.proposals.items;
  const record = items?.find(({ id }) => id === opened.record.id);
  return {
    ...opened,
    ...(record && { record }),
    left: items !== undefined && !record && !deciding,
  } as Opened & { left: boolean };
}
