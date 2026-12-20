import { type ComponentContext } from "@flame/component-sdk";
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
};
export type Notice = string | MethodOutputs[typeof METHODS.runNow];
export type Edit = { basis?: Schedule; draft: Draft };
export type ModelRead = {
  source: Pick<ComponentContext, "runtime" | "track" | "signal">;
  catalogs: Map<string, ModelInfo[]>;
  loading: boolean;
  error?: string;
};
