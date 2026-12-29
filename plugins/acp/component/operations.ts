import { useMemo } from "react";
import { bindOperations, type WorkbenchContext } from "@flame/component-sdk";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import type { METHODS } from "./methods";

type Methods = typeof METHODS;
type Output<M extends keyof Methods> = MethodOutputs[Methods[M]];

export type Agents = Output<"agents">;
export type Agent = Agents["agents"][number];
export type SessionSummary = Output<"registered">["sessions"][number];
export type NativeSessions = Output<"list">;
export type NativeSession = NativeSessions["rows"][number];
export type Session = Output<"get">;
export type Turn = NonNullable<Session["turn"]>;
export type Event = Session["events"][number];
export type Tool = NonNullable<Event["tool"]>;
export type PermissionRequest = Session["permissions"][number];
export type Option = PermissionRequest["options"][number];

export function useOperations(context: WorkbenchContext) {
  return useMemo(() => {
    if (!context.binding) {
      throw new Error("ACP sessions require their own installation");
    }
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      { scope: "installation", reference: context.binding.installationId },
    );
  }, [context]);
}

export type Operations = ReturnType<typeof useOperations>;
