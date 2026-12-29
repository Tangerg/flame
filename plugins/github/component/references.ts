import type { MethodInputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import type { METHODS } from "./methods";

/** A pull request, and the version of it when that is not the newest one. */
export type Reference = MethodInputs[(typeof METHODS)["work"]];

const NAME =
  /^([\w.-]+\/[\w.-]+)#([1-9]\d*)(?:@([\da-f]{40,64}:[\da-f]{40,64}))?$/i;
const ADDRESS =
  /^(?:https?:\/\/)?(?:www\.)?github\.com\/([\w.-]+\/[\w.-]+)\/pull\/([1-9]\d*)(?:[/?#].*)?$/i;

/** Reads what `referenceText` writes, and the address of a page on GitHub. */
export function parseReference(text: string): Reference | undefined {
  const match = NAME.exec(text) ?? ADDRESS.exec(text);
  const number = Number(match?.[2]);
  if (match && Number.isSafeInteger(number)) {
    return { repository: match[1]!, number, revision: match[3] };
  }
}

export const referenceText = ({ repository, number, revision }: Reference) =>
  `${repository}#${number}${revision ? `@${revision}` : ""}`;

/** The same for every version. GitHub does not tell apart the case of a name. */
export const pullKey = ({ repository, number }: Reference) =>
  `${repository.toLowerCase()}#${number}`;

export const pullName = ({ repository, number }: Reference) =>
  `${repository} #${number}`;

export const pullAddress = ({ repository, number }: Reference) =>
  `https://github.com/${repository}/pull/${number}`;

export const shortCommit = (sha: string) => sha.slice(0, 12);

/** What the view shows of a project: its list, or one of the pull requests. */
export interface Address {
  projectId: string;
  opened?: Reference;
}

export function parseAddress(target: string): Address {
  const [projectId = "", ...reference] = target.split("/");
  return { projectId, opened: parseReference(reference.join("/")) };
}

export const addressText = ({ projectId, opened }: Address) =>
  opened ? `${projectId}/${referenceText(opened)}` : projectId;
