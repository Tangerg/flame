import type { Translate, WorkbenchContext } from "@flame/component-sdk";
import type {
  MethodChunks,
  MethodInputs,
  MethodOutputs,
} from "./methods.generated";
import type { METHODS } from "../contracts/methods";
import type { Operations } from "./useComputer";

export type Snapshot = MethodChunks[typeof METHODS.watch];
export type Session = NonNullable<Snapshot["session"]>;
export type Approval = NonNullable<Session["approval"]>;
export type Surface = MethodOutputs[typeof METHODS.context];
export type HistoryPage = MethodOutputs[typeof METHODS.history];
export type HistoryEntry = HistoryPage["entries"][number];
export type OperationRecord = MethodOutputs[typeof METHODS.result];
export type ExecuteInput = MethodInputs[typeof METHODS.execute];

/** What every part of the view reads and speaks with. */
export interface View {
  readonly context: WorkbenchContext;
  readonly operations: Operations;
  readonly locale: string;
  readonly t: Translate;
}
