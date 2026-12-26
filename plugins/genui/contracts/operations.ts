import { z } from "zod/mini";

export const OPERATIONS_TOOL = "genui_operations";
export const actionPattern = /^op_[a-f0-9]{16}$/;

const route = z.string().check(z.minLength(1), z.maxLength(1024));
export const operationTarget = z.strictObject({
  scope: route,
  reference: route,
});
export const operationRecord = z.strictObject({
  id: z.string().check(z.regex(actionPattern)),
  binding: z.strictObject({
    source: z.strictObject({
      installationId: route,
      release: route,
      contributionId: route,
      contract: route,
      contractDigest: route,
    }),
    operation: route,
    target: operationTarget,
  }),
  kind: z.enum(["query", "command"]),
  delivery: z.enum(["single", "stream"]),
});
export type Operation = z.infer<typeof operationRecord>;
