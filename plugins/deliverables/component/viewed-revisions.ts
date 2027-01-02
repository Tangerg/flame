import { useKeptRecords, type ComponentContext } from "@flame/component-sdk";

const VIEWED = 1;

/** The versions of documents that the reader has marked as viewed. */
export function useViewedRevisions({
  component: { installationId },
}: Pick<ComponentContext, "component">) {
  const marks = useKeptRecords(
    `flame.deliverables.viewed.${installationId}.`,
    (kept) => (kept === VIEWED ? VIEWED : undefined),
  );
  return {
    get(revision: string) {
      const { value, issue } = marks.get(revision);
      return {
        // Nobody can tell while the device refuses to read its marks.
        viewed: issue?.kind === "read" ? undefined : value === VIEWED,
        issue,
      };
    },
    mark(revision: string, viewed: boolean) {
      marks.update(revision, () => (viewed ? VIEWED : undefined));
    },
  };
}
