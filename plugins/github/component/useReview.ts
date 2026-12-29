import { useRef } from "react";
import {
  contributionTopic,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { METHODS } from "./methods";
import type { Change, Operations, Work } from "./operations";
import { pullKey, type Reference } from "./references";
import { refusalCode } from "./refusals";
import { useCommand } from "./useCommand";

export function useReview(
  context: WorkbenchContext,
  operations: Operations,
  reference: Reference,
  /** The version that was asked for gives way to the newest one. */
  onNewest: () => void,
) {
  const { repository, number, revision } = reference;
  // New commits do not move someone reading an earlier revision.
  const shown = useRef<string>(undefined);
  const reading = useRuntimeSnapshot<Work>(
    context,
    [contributionTopic(context)],
    async (signal) => {
      const work = await operations.query(
        METHODS.work,
        { repository, number, revision: revision ?? shown.current },
        signal,
      );
      if (!signal.aborted) shown.current = work.selected?.id;
      return work;
    },
    { subject: revision },
  );
  const command = useCommand(
    context,
    operations,
    METHODS.update,
    `github-review/${pullKey(reference)}`,
    {
      refused(error) {
        if (refusalCode(error) === "conflict") reading.reload();
      },
    },
  );
  function showNewest() {
    shown.current = undefined;
    if (revision) {
      onNewest();
    } else {
      reading.reload();
    }
  }
  const work = reading.value;
  return {
    reading,
    work,
    command,
    showNewest,
    send: async (
      change: Pick<Change, "finding" | "decision" | "follow" | "revision">,
      then?: (work: Work) => void,
      onUnknown?: (key: string) => void,
    ) =>
      work &&
      command.send(
        { repository, number, ...change, expectedVersion: work.version },
        then,
        onUnknown,
      ),
  };
}

export type ReviewState = ReturnType<typeof useReview>;
