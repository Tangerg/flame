import {
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { JSONNumber } from "@frame/sdk/json";
import { METHODS } from "./methods";
import type { ChangedFile, FilePage, Operations } from "./operations";
import type { Reference } from "./references";

interface Changes {
  head: string;
  files: readonly ChangedFile[];
  /** GitHub names no more files than these. */
  limitReached: boolean;
}

const PAGE = 100;

/** What the pull request changes, read once a reader wants it at `head`. */
export function useChanges(
  context: WorkbenchContext,
  operations: Operations,
  { repository, number }: Reference,
  head: string | undefined,
  /** GitHub has newer commits, and lists the files of those alone. */
  onMoved: () => void,
) {
  return useRuntimeSnapshot<Changes | undefined>(
    context,
    [],
    async (signal, previous) => {
      if (head === undefined || previous?.head === head) return previous;
      const pull = { repository, number };
      const files: ChangedFile[] = [];
      let limitReached = false;
      let page: JSONNumber | undefined = 1;
      while (page !== undefined) {
        const listed: FilePage = await operations.query(
          METHODS.files,
          { ...pull, page, limit: PAGE },
          signal,
        );
        files.push(...listed.files);
        limitReached = listed.limitReached;
        page = listed.nextPage;
      }
      const now = await operations.query(METHODS.pull, pull, signal);
      if (now.head.sha === head) return { head, files, limitReached };
      onMoved();
      return previous;
    },
    { refreshOn: head },
  );
}
