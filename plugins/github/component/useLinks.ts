import {
  contributionTopic,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { METHODS } from "./methods";
import type { Links, Operations } from "./operations";
import { pullKey, type Reference } from "./references";
import { refusalCode } from "./refusals";
import { useCommand } from "./useCommand";

/** As many as a project keeps. */
export const MAX_LINKS = 16;

/** The pull requests a project keeps at hand. */
export function useLinks(
  context: WorkbenchContext,
  operations: Operations,
  projectId: string,
) {
  const reading = useRuntimeSnapshot<Links>(
    context,
    [contributionTopic(context)],
    (signal) => operations.query(METHODS.links, { projectId }, signal),
    { subject: projectId },
  );
  const { value, reload } = reading;
  const command = useCommand(
    context,
    operations,
    METHODS.setLinks,
    `github-review-links/${projectId}`,
    {
      refused(error) {
        if (refusalCode(error) === "conflict") reload();
      },
    },
  );
  const links: readonly Reference[] = value?.links ?? [];
  const save = async (links: Reference[], then?: () => void) =>
    value && command.send({ projectId, revision: value.revision, links }, then);
  const isSame = (reference: Reference) => (link: Reference) =>
    pullKey(link) === pullKey(reference);
  return {
    reading,
    links,
    command,
    has: (reference: Reference) => links.some(isSame(reference)),
    add: (reference: Reference, then?: () => void) =>
      save([...links, reference], then),
    remove: (reference: Reference, then: () => void) =>
      save(
        links.filter((link) => !isSame(reference)(link)),
        then,
      ),
  };
}

export type LinksState = ReturnType<typeof useLinks>;
