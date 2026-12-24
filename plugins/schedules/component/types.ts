import { type WorkbenchContext } from "@flame/component-sdk";
import { type ModelInfo } from "@flame/runtime-client/wire";
import {
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS, type AuthoringMethod } from "./methods";
export type Schedule = MethodOutputs[typeof METHODS.list]["rows"][number];
export type Page = MethodOutputs[typeof METHODS.list];
export type Draft = MethodInputs[typeof METHODS.create] &
  Pick<Schedule, "modelSelection">;
export type Command = {
  method: AuthoringMethod;
  label: string;
  /** The listed schedule it changes, and what that row says meanwhile. */
  row?: { id: string; progress: string };
  /** It asks for the outcome of a command that was never answered. */
  recovering?: true;
};
export type Outcome =
  | { kind: "completed"; text: string }
  | { kind: "started"; sessionId: string }
  | { kind: "problem"; text: string; field?: keyof Draft };
export type Edit = { basis?: Schedule; draft: Draft };
export type ProjectRead = {
  items: readonly { id: string; name: string }[];
  error?: string;
};
export type ModelRead = {
  source: Pick<WorkbenchContext, "runtime" | "track" | "signal">;
  catalogs: Map<string, ModelInfo[]>;
  loading: boolean;
  error?: string;
};
