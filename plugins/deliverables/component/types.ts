import type { FileSaveResult } from "@flame/component-sdk";
import type { en } from "./locales/en";
import type {
  METHODS as DECLARATIONS,
  MethodInputs,
  MethodOutputs,
} from "./methods.generated";
import { METHODS } from "../contracts/methods";

export type DocumentRead = MethodOutputs[typeof METHODS.read];
export type Header = MethodOutputs[typeof METHODS.list]["entries"][number];
export type Revision = DocumentRead["revision"];
export type RevisionSummary = Pick<
  Revision,
  "id" | "createdAt" | "operation" | "parent"
> & { code?: string };
export type Assessment = MethodOutputs[typeof METHODS.assessment];
export type Thread = MethodOutputs[typeof METHODS.threads]["entries"][number];
export type Suggestion =
  MethodOutputs[typeof METHODS.suggestions]["entries"][number];
export type Asset = Revision["native"];
export type Upload = MethodOutputs[typeof METHODS.upload];
export type Provenance = MethodInputs[typeof METHODS.create]["provenance"];

export type CommandMethod = {
  [
    K in keyof typeof DECLARATIONS
  ]: (typeof DECLARATIONS)[K]["kind"] extends "command" ? K : never;
}[keyof typeof DECLARATIONS];

export interface CommandSubject {
  title: string;
  id?: string;
  format?: Header["format"];
}

export interface CommandFailure {
  kind: "error";
  error: unknown;
  method?: CommandMethod;
  subject?: CommandSubject;
}

export type Notice =
  | {
      kind: "command";
      message: keyof typeof en;
      revision?: Revision;
    }
  | { kind: "asset"; asset: Asset; filename: string; error?: unknown }
  | { kind: "canceled"; method: CommandMethod }
  | CommandFailure
  | {
      kind: "save";
      result: FileSaveResult;
      filename: string;
    };
