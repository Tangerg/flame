import {
  contributionTopic,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { Operations } from "./operations";

/** Everything the project keeps. A change of a material also changes what cites it. */
export const useLists = (
  context: WorkbenchContext,
  operations: Operations,
  project: string,
  locale: string,
) =>
  useRuntimeSnapshot(
    context,
    [contributionTopic(context)],
    (signal) => readLists(operations, project, locale, signal),
    project,
  );

export type Lists = NonNullable<ReturnType<typeof useLists>["value"]>;

export async function readLists(
  operations: Operations,
  project: string,
  locale: string,
  signal: AbortSignal,
) {
  const [materials, claims, receipts] = await Promise.all([
    operations.ask("materials", { project }, signal),
    operations.ask("claims", { project }, signal),
    operations.ask("works", { project }, signal),
  ]);
  const works = await Promise.allSettled(
    receipts.map(({ id, revision }) =>
      operations.ask("work", { project, id, revision }, signal),
    ),
  );
  const { compare } = new Intl.Collator(locale, { numeric: true });
  return {
    materials: materials.toSorted((a, b) => compare(a.title, b.title)),
    claims: claims.toSorted(({ statement: a = "" }, { statement: b = "" }) =>
      compare(a, b),
    ),
    works: works
      .flatMap((work) => (work.status === "fulfilled" ? work.value : []))
      .toSorted((a, b) => compare(a.title, b.title)),
    /** Why the other deliverables could not be read. */
    unread: works.flatMap((work): unknown[] =>
      work.status === "rejected" ? [work.reason] : [],
    ),
  };
}
