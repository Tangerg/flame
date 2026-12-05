import type { Translate } from "@flame/component-sdk";
import { pluginContract } from "@flame/runtime-client";
import type { PluginCallRoute } from "@flame/runtime-client/wire";
import { parseJSON } from "@frame/sdk/json";
import { z } from "zod3";

const dataset = z.object({
  project: z.string().min(1),
  datasetId: z.string().min(1),
});
const revision = z.number().int().nonnegative().safe();
const importSales = dataset.extend({
  expectedRevision: revision,
  filename: z.string().min(1),
  csv: z.string(),
}).strict();
const calculateSales = dataset.extend({
  revision: revision.positive(),
  parameters: z.object({ costBasisPoints: revision }).strict(),
}).strict();

type CommandReview = {
  binding: PluginCallRoute;
  input: string;
};

export function describeCommand(review: CommandReview, t: Translate) {
  const { binding } = review;
  const contract = pluginContract(binding.contract);
  const member = contract.methods.find(
    (method): method is Record<string, unknown> =>
      method !== null &&
      typeof method === "object" &&
      "name" in method &&
      method.name === binding.method,
  );
  const description =
    typeof member?.description === "string" ? member.description.trim() : undefined;
  const business =
    contract.reference === "flame.analysis.v1" &&
    binding.contribution === "sales-analysis" &&
    binding.target.scope === "installation" &&
    binding.target.reference === binding.installationId;
  if (!business) return { description };

  const input = parseJSON(review.input);
  if (binding.method === "flame.analysis/import-sales.v1") {
    const parsed = importSales.safeParse(input);
    if (parsed.success) {
      const data = parsed.data;
      return {
        action: t("interaction.sales.import"),
        project: data.project,
        facts: [
          [t("interaction.dataset"), data.datasetId],
          [t("interaction.expectedRevision"), String(data.expectedRevision)],
          [t("interaction.file"), data.filename],
        ] as const,
      };
    }
  } else if (binding.method === "flame.analysis/run-sales.v1") {
    const parsed = calculateSales.safeParse(input);
    if (parsed.success) {
      const data = parsed.data;
      return {
        action: t("interaction.sales.calculate"),
        project: data.project,
        facts: [
          [t("interaction.dataset"), data.datasetId],
          [t("interaction.revision"), String(data.revision)],
          [t("interaction.cost"), String(data.parameters.costBasisPoints)],
        ] as const,
      };
    }
  }
  return { description };
}
