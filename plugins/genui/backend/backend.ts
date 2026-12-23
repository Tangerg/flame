import { Backend, Refusal, type RuntimeClient } from "@flame/backend-sdk";
import { z } from "zod/mini";
import { OPERATIONS_TOOL, operationTarget } from "../contracts/operations";
import { OperationCatalog } from "./operationCatalog";

const PAGE_SIZE = 20;
const request = z.strictObject({
  query: z.optional(
    z
      .string()
      .check(
        z.trim(),
        z.minLength(1),
        z.describe(
          "Find methods by a case-insensitive substring of the plugin name, contribution ID or method name. Use a short, distinctive keyword.",
        ),
      ),
  ),
  installation_id: z.optional(
    z
      .string()
      .check(
        z.minLength(1),
        z.describe("Filter by an installation_id from the operation list."),
      ),
  ),
  contribution: z.optional(
    z
      .string()
      .check(
        z.minLength(1),
        z.describe("Filter by a contribution within that installation."),
      ),
  ),
  method: z.optional(
    z
      .string()
      .check(
        z.minLength(1),
        z.describe(
          "Select one method by its listed name. Requires installation_id and contribution.",
        ),
      ),
  ),
  target: z.optional(
    operationTarget.check(
      z.describe(
        "For a non-installation method, supply its listed scope and the exact target reference. Omit for installation methods.",
      ),
    ),
  ),
  offset: z.optional(
    z
      .int()
      .check(
        z.minimum(0),
        z.describe(
          "Start at the previous page's next_offset. Omit for the first page.",
        ),
      ),
  ),
});

export function createBackend(): Backend {
  const backend = new Backend({
    name: "genui",
    toolSummary:
      "Look up external plugin actions for buttons. For local interaction use the flame-genui skill.",
  });
  let runtime: RuntimeClient | undefined;
  backend.onSetup((context) => {
    runtime = context.runtime;
  });
  backend.tool(
    {
      name: OPERATIONS_TOOL,
      title: "Look up interface actions",
      description:
        "Find plugin methods to invoke from an interactive answer. Local controls need no method.\n\n" +
        "List methods with a query when the plugin or action is known. To select one, pass only its installation_id, contribution, method and applicable target. Copy the returned action into the event name and use the method's input schema for its context.\n\n" +
        "Selecting an action does not run it or grant access. Use only when the user will invoke a plugin from the interface.",
      inputSchema: z.toJSONSchema(request) as { type: "object" },
      effect: "safe",
    },
    async (context, input) => {
      if (!runtime)
        throw new Refusal(
          "runtime_unavailable",
          "Plugin actions are unavailable.",
        );
      const { installation_id, contribution, method, target, query, offset } =
        request.parse(input);
      if (
        (contribution && !installation_id) ||
        (target && !method) ||
        (method &&
          (!installation_id || !contribution || query || offset !== undefined))
      ) {
        throw new Refusal(
          "invalid_operation",
          "Select a listed installation and contribution for a method. Only lists accept query and offset.",
        );
      }
      const catalog = await OperationCatalog.load(
        runtime,
        context,
        installation_id,
      );
      if (method && installation_id && contribution) {
        const { content, details } = await catalog.bind(
          installation_id,
          contribution,
          method,
          target,
        );
        return {
          output: {
            content: [{ kind: "text", text: JSON.stringify(content) }],
            details,
          },
        };
      }
      const methods = catalog.describe(contribution, query);
      const start = offset ?? 0;
      const end = start + PAGE_SIZE;
      const page = {
        entries: methods.slice(start, end),
        ...(end < methods.length ? { next_offset: end } : {}),
      };
      return {
        output: { content: [{ kind: "text", text: JSON.stringify(page) }] },
      };
    },
  );
  return backend;
}
