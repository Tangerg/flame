import { shortName } from "@flame/ui";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import type { METHODS } from "./methods";

export type Schedule = MethodOutputs[typeof METHODS.list]["rows"][number];

/** What someone writes to make a schedule. */
export type Fields = Required<
  Omit<MethodInputs[typeof METHODS.create], "enabled">
>;

export const fieldsOf = ({
  title,
  instructions,
  cron,
  timeZone,
  projectId = "",
  cwd,
  modelSelection: { provider, model, reasoningEffort },
}: Schedule): Fields => ({
  title,
  instructions,
  cron,
  timeZone,
  projectId,
  cwd,
  modelSelection: { provider, model, reasoningEffort },
});

/** What `next` changes about `before`. */
export function changesTo(before: Fields, next: Partial<Fields>) {
  const changed = (key: string) =>
    JSON.stringify(next[key as keyof Fields]) !==
    JSON.stringify(before[key as keyof Fields]);
  return Object.fromEntries(
    Object.entries(next).filter(([key]) => changed(key)),
  ) as Partial<Fields>;
}

/** An unnamed schedule goes by the beginning of its instructions. */
export const nameOf = ({ title, instructions }: Schedule) =>
  shortName(title || instructions);

export const trimmed = (fields: Partial<Fields>): Partial<Fields> =>
  Object.fromEntries(
    Object.entries(fields).map(([key, value]) => [
      key,
      typeof value === "string" ? value.trim() : value,
    ]),
  );
