import { useRef } from "react";
import {
  contributionTopic,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { compareJSONNumbers } from "@frame/sdk/json";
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
  const known = useRef<Work>(undefined);
  const shown = useRef<string>(undefined);

  // An answer on its way may be older than what a command has returned since.
  function latest(observed: Work): Work {
    const work =
      known.current &&
      compareJSONNumbers(known.current.version, observed.version) > 0
        ? known.current
        : observed;
    known.current = work;
    shown.current = work.selected?.id;
    return work;
  }

  const reading = useRuntimeSnapshot<Work>(
    context,
    [contributionTopic(context)],
    async (signal) => {
      // The version being read stays while newer ones arrive.
      const wanted = () => revision ?? shown.current;
      for (;;) {
        const input = { repository, number, revision: wanted() };
        const work = await operations.query(METHODS.work, input, signal);
        // A command may have gone on to another version meanwhile.
        if (input.revision === wanted()) return latest(work);
      }
    },
    revision,
  );
  const command = useCommand(
    context,
    operations,
    METHODS.update,
    `github-review/${pullKey(reference)}`,
    {
      settled(output) {
        const work = latest(output);
        reading.adopt(work);
        if (revision && work.selected?.id !== revision) onNewest();
      },
      refused(error) {
        if (refusalCode(error) === "conflict") reading.reload();
      },
    },
  );
  const work = reading.value;
  return {
    reading,
    work,
    command,
    showNewest() {
      shown.current = undefined;
      if (revision) onNewest();
      else reading.reload();
    },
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
