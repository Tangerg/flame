import { useMemo } from "react";
import {
  bindOperations,
  type OperationContext,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { projectNumbers, type JSONNumber } from "@frame/sdk/json";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "./methods";

type Methods = typeof METHODS;

/** The same data with the numbers of JavaScript, which hold every number here. */
type Plain<T> = T extends JSONNumber
  ? number
  : T extends readonly (infer Item)[]
    ? Plain<Item>[]
    : T extends object
      ? { [Key in keyof T]: Plain<T[Key]> }
      : T;

export type Input<M extends keyof Methods> = Plain<MethodInputs[Methods[M]]>;
export type Output<M extends keyof Methods> = Plain<MethodOutputs[Methods[M]]>;

export type Material = Output<"materials">[number];
export type MaterialPage = Output<"material">;
export type Match = Output<"search">[number];
export type Claim = Output<"review">["claims"][number];
/** The searchable fields and review status of a saved deliverable. */
export type ListedWork = Output<"review">["works"][number];
export type ClaimText = Output<"claim">;
export type Evidence = ClaimText["evidence"][number];
export type Citation = Input<"acceptClaim">["citations"][number];
export type Work = Output<"work">;
export type Method = Input<"acceptWork">["method"];
export type PDFSource = Input<"importPDF">["source"];

export function bindResearch(context: OperationContext) {
  if (!context.binding) {
    throw new Error("Project research requires its own contribution");
  }
  const operations = bindOperations<MethodInputs, MethodOutputs>(
    context,
    CAPABILITY_JSON,
    { scope: "installation", reference: context.binding.installationId },
  );
  return {
    ...operations,
    ask: async <M extends keyof Methods>(
      question: M,
      input: Input<M>,
      signal?: AbortSignal,
    ) =>
      projectNumbers(
        await operations.query(
          METHODS[question],
          input as MethodInputs[Methods[M]],
          signal,
        ),
      ) as Output<M>,
  };
}

export type Operations = ReturnType<typeof bindResearch>;

export const useOperations = (context: WorkbenchContext) =>
  useMemo(() => bindResearch(context), [context]);

const { input: importText } = JSON.parse(CAPABILITY_JSON).methods.find(
  ({ name }: { name: string }) => name === METHODS.importText,
);
/** As many characters as a material holds. */
export const MAX_TEXT: number =
  importText.$defs[importText.properties.content.$ref.slice("#/$defs/".length)]
    .properties.text.maxLength;

/** Shows a document of Deliverables, at one page of a rendering if that is given. */
export const openDocument = (
  context: WorkbenchContext,
  {
    installationId,
    id: document,
    revision,
  }: { installationId: string; id: string; revision: string },
  origin: HTMLElement,
  render?: { id: string; page: number },
) =>
  context.views?.openRelatedMaterial?.(
    "research-artifacts",
    installationId,
    "document",
    JSON.stringify({ document, revision, render }),
    origin,
  );
