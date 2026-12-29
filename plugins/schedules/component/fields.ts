import { sameFolder, type FolderSelection } from "@flame/component-sdk";
import { shortName } from "@flame/ui";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import type { METHODS } from "./methods";

/** A saved definition with the workspace captured by the scheduler. */
export type Schedule = MethodOutputs[typeof METHODS.list]["rows"][number];

/** What someone writes to make a schedule. */
export type Fields = Required<
  Omit<MethodInputs[typeof METHODS.create], "enabled" | "locator">
> & { folder: FolderSelection };

/** Start the edit with the saved workspace, even if the path has since been reused. */
export const fieldsOf = ({
  title,
  instructions,
  cron,
  timeZone,
  projectId = "",
  cwd,
  workspaceId,
  modelSelection: { provider, model, reasoningEffort },
}: Schedule): Fields => ({
  title,
  instructions,
  cron,
  timeZone,
  projectId,
  folder: { hostPath: cwd, workspaceId },
  modelSelection: { provider, model, reasoningEffort },
});

/** What `next` changes about `before`. */
export function changesTo(before: Fields, next: Partial<Fields>) {
  const { folder, modelSelection, ...simple } = next;
  const changes: Partial<Fields> = Object.fromEntries(
    Object.entries(simple).filter(
      ([key, value]) => value !== before[key as keyof Fields],
    ),
  );
  if (folder && !sameFolder(before.folder, folder)) changes.folder = folder;
  const previous = before.modelSelection;
  if (
    modelSelection &&
    (modelSelection.provider !== previous.provider ||
      modelSelection.model !== previous.model ||
      modelSelection.reasoningEffort !== previous.reasoningEffort)
  ) {
    changes.modelSelection = modelSelection;
  }
  return changes;
}

/** An unnamed schedule goes by the beginning of its instructions. */
export const nameOf = ({ title, instructions }: Schedule) =>
  shortName(title || instructions);

/** Trim text fields without changing structured choices. */
export const trimmed = (fields: Partial<Fields>): Partial<Fields> =>
  Object.fromEntries(
    Object.entries(fields).map(([key, value]) => [
      key,
      typeof value === "string" ? value.trim() : value,
    ]),
  );
