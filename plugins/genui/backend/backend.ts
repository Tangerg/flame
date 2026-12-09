import { runtime } from "@flame/backend-sdk";
import { Backend, Refusal } from "@flame/backend-sdk/mcp";
import {
  InvalidPresentation,
  Presentation,
  PresentationRequest,
  documentSchema,
  limits,
  operationSchema,
  requestSchema,
} from "../contracts/document";
import manifest from "../package/plugin.json";
import { OperationCatalog } from "./operationCatalog";
import {
  A2UI_VERSION,
  CATALOG_ID,
  catalog as trustedCatalog,
} from "../contracts/catalog";
import { Schemas } from "@a2ui/web_core/v1_0";
import { z } from "zod/mini";

const PRESENT_TOOL = "present";
const CATALOG_TOOL = "catalog";
const INVALID_PRESENTATION = "invalid_presentation";
const PAGE_SIZE = 20;

// Model-facing field descriptions; requestSchema still owns validation.
const operation = operationSchema.shape;
const presentInput = z.extend(requestSchema, {
  title: requestSchema.shape.title.check(
    z.describe("A short title shown above the interface."),
  ),
  messages: requestSchema.shape.messages.check(
    z.describe(
      "A2UI messages in order, starting with createSurface. genui_catalog with kind `catalog` returns their schema.",
    ),
  ),
  operations: z
    .array(
      z.extend(operationSchema, {
        id: operation.id.check(
          z.describe(
            "The name action events use to call this method; its state and output appear at /data/operations/<id>. Must be unique and not followup or resetDraft.",
          ),
        ),
        installationId: operation.installationId.check(
          z.describe(
            "The installationId genui_catalog returned for the method.",
          ),
        ),
        contribution: operation.contribution.check(
          z.describe("The contribution genui_catalog returned for the method."),
        ),
        method: operation.method.check(
          z.describe("The method name genui_catalog returned."),
        ),
        target: operation.target.check(
          z.describe(
            "What the method acts on, as {scope, reference}. Omit it when the method's target is installation; otherwise give that target scope and the id of the object.",
          ),
        ),
      }),
    )
    .check(
      z.maxLength(limits.operations),
      z.describe(
        "Plugin methods the interface's actions can call, as listed by genui_catalog. Pass an empty array when it calls none.",
      ),
    ),
});

export function createBackend(): Backend {
  const backend = new Backend({
    name: manifest.name,
    version: manifest.version,
    instructions:
      "Show the user interactive forms, tables, charts and controls inside the conversation.",
  });
  backend.tool(
    {
      name: PRESENT_TOOL,
      title: "Present an interactive interface",
      description:
        "Show the user an interactive interface, such as a form, table or chart, inside the conversation.\n\n" +
        "Use it when the user can review, compare, choose or edit something more easily in an interface than in text, or when buttons should call plugin operations. Call genui_catalog with kind `catalog` first for the message schema and components.\n\n" +
        `Pass a title, A2UI ${A2UI_VERSION} messages and the operations the interface calls. Every message carries \`"version": "${A2UI_VERSION}"\`; older A2UI formats are refused. Start each surface with createSurface, using catalogId \`${CATALOG_ID}\`, a unique surfaceId and sendDataModel \`false\`, then add updateComponents or updateDataModel messages if needed.\n\n` +
        "In the data model, put display values under /data and the starting values of editable controls under /draft: TextField, CheckBox and Slider must bind value to a path below /draft. Later updateDataModel messages may write only named fields below /data. Use strings for identifiers and exact quantities.\n\n" +
        "An action event names `followup`, `resetDraft` or an operation id. `followup` sends its context's message and payload back to you as a new user message, and `resetDraft` restores the starting /draft values. An operation event calls that plugin method with the event context as its input: queries run at once, and commands first ask the user to review them. Each operation's state appears at /data/operations/<id>, with its output under /data/operations/<id>/data for tables and charts to bind.",
      inputSchema: z.toJSONSchema(presentInput, { io: "input" }) as {
        type: "object";
      },
      outputSchema: z.toJSONSchema(documentSchema, { io: "input" }) as {
        type: "object";
      },
      annotations: {
        readOnlyHint: true,
        destructiveHint: false,
        idempotentHint: true,
        openWorldHint: false,
      },
    },
    async (context, input) => {
      context.signal.throwIfAborted();
      let presentation: Presentation;
      try {
        const request = PresentationRequest.parse(input);
        const operations = request.operations();
        const contributions = operations.length
          ? new OperationCatalog(
              (await (await runtime(context)).plugins.list(context.signal))
                .data,
            ).capture(operations)
          : [];
        presentation = Presentation.accept(request, contributions);
      } catch (cause) {
        if (cause instanceof InvalidPresentation) {
          const refusal = new Refusal(INVALID_PRESENTATION, cause.message);
          refusal.cause = cause;
          throw refusal;
        }
        throw cause;
      }
      return {
        structuredContent: presentation.snapshot(),
        content: [{ type: "text", text: presentation.text() }],
      };
    },
  );
  backend.tool(
    {
      name: CATALOG_TOOL,
      title: "Read interface components and operations",
      description:
        "Read the components genui_present supports, or the plugin operations an interface can call.\n\n" +
        `Call it with kind \`catalog\` before your first genui_present call. It returns the A2UI ${A2UI_VERSION} message schema and the Flame catalog: its components, functions and rules.\n\n` +
        `Call it with kind \`operations\` to list the plugin methods that interface actions can call, ${PAGE_SIZE} per page; pass the returned nextOffset as offset for the next page. Filter by installationId, and by contribution within it. Add method together with installationId and contribution to read that method's input and output schemas instead of the list. Copy installationId, contribution and method exactly into genui_present's operations.\n\n` +
        "This only reads; it never runs an operation or grants permission.",
      inputSchema: {
        type: "object",
        properties: {
          kind: {
            type: "string",
            enum: ["catalog", "operations"],
            description:
              "What to read: `catalog` for the message schema and components, or `operations` for plugin methods that interfaces can call.",
          },
          installationId: {
            type: "string",
            minLength: 1,
            description:
              "With kind `operations`, list only the methods of this plugin installation.",
          },
          contribution: {
            type: "string",
            minLength: 1,
            description:
              "With kind `operations`, list only the methods of this contribution. Requires installationId.",
          },
          method: {
            type: "string",
            minLength: 1,
            description:
              "With kind `operations`, return this method's input and output schemas instead of a list. Requires installationId and contribution.",
          },
          offset: {
            type: "integer",
            minimum: 0,
            description:
              "With kind `operations`, the index of the first method to list. Defaults to 0; pass the previous page's nextOffset to continue.",
          },
        },
        required: ["kind"],
        additionalProperties: false,
      },
      annotations: {
        readOnlyHint: true,
        destructiveHint: false,
        idempotentHint: true,
        openWorldHint: false,
      },
    },
    async (context, input) => {
      const { kind, installationId, contribution, method, offset } = input as {
        kind: "catalog" | "operations";
        installationId?: string;
        contribution?: string;
        method?: string;
        offset?: number;
      };
      const page = <T>(entries: T[]) => {
        const start = offset ?? 0;
        const end = start + PAGE_SIZE;
        return {
          entries: entries.slice(start, end),
          ...(end < entries.length ? { nextOffset: end } : {}),
        };
      };
      let catalog: Record<string, unknown>;
      if (kind === "catalog") {
        if (
          installationId !== undefined ||
          contribution !== undefined ||
          method !== undefined ||
          offset !== undefined
        )
          throw new Refusal(
            "invalid_catalog_request",
            "Trusted catalog discovery accepts only kind.",
          );
        catalog = {
          protocol: Schemas.A2uiMessageSchemaRaw,
          catalog: trustedCatalog.toJson(),
        };
      } else {
        if (
          (contribution !== undefined && installationId === undefined) ||
          (method !== undefined &&
            (installationId === undefined ||
              contribution === undefined ||
              offset !== undefined))
        )
          throw new Refusal(
            "invalid_catalog_request",
            "Method discovery requires installationId and contribution; offset only pages an index.",
          );
        const operations = new OperationCatalog(
          (await (await runtime(context)).plugins.list(context.signal)).data,
        );
        try {
          catalog =
            method === undefined
              ? {
                  operations: page(
                    operations.describe(installationId, contribution),
                  ),
                }
              : {
                  operation: operations.method(
                    installationId!,
                    contribution!,
                    method,
                  ),
                };
        } catch (cause) {
          if (cause instanceof InvalidPresentation)
            throw new Refusal("invalid_catalog_request", cause.message);
          throw cause;
        }
      }
      return {
        structuredContent: catalog,
        content: [{ type: "text", text: JSON.stringify(catalog) }],
      };
    },
  );
  return backend;
}
