import type { TopicName } from "@flame/runtime-client/wire";

/** The catalogs of the Runtime that the app observes, beside those of the workspaces in use. */
export const OBSERVED_CATALOGS = [
  "workspaces",
  "sessions",
  "requests",
  "settings",
  "goals",
  "plan",
  "models",
  "policy",
  "projects",
  "shells",
  "plugins",
  "backends",
  "bindings",
] as const satisfies readonly TopicName[];

export type ObservedCatalog = (typeof OBSERVED_CATALOGS)[number] | "workspace";

/** What has changed in the Runtime. A list that is empty or missing leaves open which ones. */
export interface CatalogChange {
  readonly topics: readonly TopicName[];
  readonly sessionIds?: readonly string[];
  readonly workspaceIds?: readonly string[];
  /** The files of the workspaces. */
  readonly paths?: readonly string[];
}
