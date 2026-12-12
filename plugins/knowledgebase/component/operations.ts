import { useMemo } from "react";
import { bindOperations, type ComponentContext } from "@flame/component-sdk";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";

export const researchArtifacts = "research-artifacts";

export function openResearchDocument(
  context: ComponentContext,
  source: { installationId: string; id: string; revision: string },
  origin: HTMLElement,
  render?: { id: string; page: number },
) {
  return context.views?.openRelatedMaterial?.(
    researchArtifacts,
    source.installationId,
    "document",
    JSON.stringify({ document: source.id, revision: source.revision, render }),
    origin,
  );
}

export const importMaterial = "flame.knowledgebase/import.v1";
export const readMaterial = "flame.knowledgebase/read.v2";

const importSchema = JSON.parse(CAPABILITY_JSON).methods.find(
  (method: { name: string }) => method.name === importMaterial,
).input;
export const maxMaterialCodePoints: number =
  importSchema.$defs[
    importSchema.properties.content.$ref.slice("#/$defs/".length)
  ].properties.text.maxLength;

export function useResearchOperations(context: ComponentContext) {
  return useMemo(() => {
    if (!context.binding)
      throw new Error("Project Research requires its own contribution");
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      {
        scope: "installation",
        reference: context.binding.installationId,
      },
    );
  }, [context]);
}

export type ResearchOperations = ReturnType<typeof useResearchOperations>;
