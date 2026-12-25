import type { Translate } from "@flame/component-sdk";
import { isJSONObject } from "@frame/sdk/json";
import type { Agents } from "./operations";

const SESSION_ID = /^[a-f0-9]{64}$/;

export const NEW = "new";
export const FIND = "find";

/** What an address of the view leads to: a session, a way to one, or the list. */
export const placeOf = (target: string) =>
  target === NEW || target === FIND || SESSION_ID.test(target)
    ? target
    : undefined;

/** The messages that are not sent yet, by the place they are written at. */
export const parseMessages = (kept: unknown) =>
  isJSONObject(kept) &&
  Object.values(kept).every((text) => typeof text === "string")
    ? (kept as Readonly<Record<string, string>>)
    : undefined;

export const sessionName = ({ title }: { title?: string }, t: Translate) =>
  title || t("common.untitledSession");

export const folderName = (path: string) =>
  path.split("/").filter(Boolean).at(-1) ?? path;

/** A path as it reads from a folder, or in full when it leads elsewhere. */
export function pathWithin(folder: string, path: string) {
  const start = folder.endsWith("/") ? folder : `${folder}/`;
  return path.startsWith(start) ? path.slice(start.length) : path;
}

/** Calls agents as their settings do. An agent that left them has its own name. */
export const agentNames =
  (known: Agents | undefined) =>
  ({
    agentId = known?.defaultAgentId,
    agent = "",
  }: {
    agentId?: string;
    agent?: string;
  }) =>
    known?.agents.find(({ id }) => id === agentId)?.name ?? agent;
