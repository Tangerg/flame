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

export type Links = Output<"links">;
export type Pull = Output<"pull">;
export type FilePage = Output<"files">;
export type ChangedFile = FilePage["files"][number];
export type Work = Output<"work">;
export type Version = Work["versions"][number];
export type Finding = Work["findings"][number];
export type Decision = Finding["decisions"][number];
export type Disposition = Decision["disposition"];
export type Recheck = NonNullable<Version["recheck"]>;
export type Rechecked = Recheck["findings"][number];
export type Comment = Work["discussion"][number];
export type Change = MethodInputs[Methods["update"]];
export type CheckoutTarget = MethodInputs[Methods["checkout"]];

export function useOperations(context: WorkbenchContext) {
  return useMemo(() => {
    if (!context.binding) {
      throw new Error("GitHub reviews require their own contribution");
    }
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      { scope: "installation", reference: context.binding.installationId },
    );
  }, [context]);
}

export type Operations = ReturnType<typeof useOperations>;
