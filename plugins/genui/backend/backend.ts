import {
  Backend,
  Refusal,
  type CallContext,
  type RuntimeClient,
} from "@flame/backend-sdk";
import {
  InvalidPresentation,
  Presentation,
  PresentationRequest,
  documentSchema,
  limits,
  operationSchema,
  requestSchema,
} from "../contracts/document";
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
const target = operation.target.def.innerType.shape;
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
    .optional(
      z
        .array(
          z.strictObject({
            id: operation.id.check(
              z.describe(
                "The name action events use to call this method; its state and output appear at /data/operations/<id>. Must be unique and not followup or resetDraft.",
              ),
            ),
            installation_id: operation.installationId.check(
              z.describe("The installation_id genui_catalog returned."),
            ),
            contribution: operation.contribution.check(
              z.describe("The contribution genui_catalog returned."),
            ),
            method: operation.method.check(
              z.describe("The method name genui_catalog returned."),
            ),
            target: z
              .optional(
                z.strictObject({
                  scope: target.scope.check(
                    z.describe(
                      "The method's target, as genui_catalog lists it.",
                    ),
                  ),
                  reference: target.reference.check(
                    z.describe("The id of the object the method acts on."),
                  ),
                }),
              )
              .check(
                z.describe(
                  "What the method acts on. Omit it when genui_catalog lists the method's target as installation.",
                ),
              ),
          }),
        )
        .check(z.maxLength(limits.operations)),
    )
    .check(
      z.describe(
        "Methods the interface can call, copied from genui_catalog. Omit for an interface without plugin actions.",
      ),
    ),
});

// The model names an operation's installation in snake_case; the accepted
// document keeps the wire spelling.
function wireRequest(input: unknown): unknown {
  const { operations = [], ...request } = input as {
    operations?: Array<{ installation_id: string }>;
  };
  return {
    ...request,
    operations: operations.map(({ installation_id, ...operation }) => ({
      ...operation,
      installationId: installation_id,
    })),
  };
}

export function createBackend(): Backend {
  const backend = new Backend({
    name: "genui",
    toolSummary:
      "Show the user interactive forms, tables, charts and controls inside the conversation.",
  });
  let runtime: RuntimeClient | undefined;
  backend.onSetup((context) => {
    runtime = context.runtime;
  });
  const installations = async (context: CallContext) => {
    if (!runtime)
      throw new Refusal(
        "runtime_unavailable",
        "Plugin operations need the Runtime import.",
      );
    const listed = (await runtime["plugins.list"]!(
      {},
      { signal: context.signal, invocation: context.invocation },
    )) as { data: ConstructorParameters<typeof OperationCatalog>[0] };
    return listed.data;
  };
  backend.tool(
    {
      name: PRESENT_TOOL,
      title: "Show an interactive view",
      description:
        "Show an interactive form, table or chart in the conversation.\n\n" +
        "Use a view when the user benefits from filtering, comparing or editing data. For a simple question, use ask_user when available. Read genui_catalog first for the message schema and supported components.\n\n" +
        `Pass a title, A2UI ${A2UI_VERSION} messages and the operations the interface calls. Every message carries \`"version": "${A2UI_VERSION}"\`; older A2UI formats are refused. Start each surface with createSurface, using catalogId \`${CATALOG_ID}\`, a unique surfaceId and sendDataModel \`false\`, then add updateComponents or updateDataModel messages if needed.\n\n` +
        "In the data model, put display values under /data and the starting values of editable controls under /draft: TextField, CheckBox and Slider must bind value to a path below /draft. Later updateDataModel messages may write only named fields below /data. Use strings for identifiers and exact quantities.\n\n" +
        "An action event names `followup`, `resetDraft` or an operation id. `followup` sends its context's message and payload back to you as a new user message, and `resetDraft` restores the starting /draft values. An operation event calls that plugin method with the event context as its input: queries run at once, and commands first ask the user to review them. Each operation's state appears at /data/operations/<id>, with its output under /data/operations/<id>/data for tables and charts to bind.",
      inputSchema: z.toJSONSchema(presentInput, { io: "input" }) as {
        type: "object";
      },
      outputSchema: z.toJSONSchema(documentSchema, { io: "input" }) as {
        type: "object";
      },
      effect: "safe",
    },
    async (context, input) => {
      context.signal.throwIfAborted();
      let presentation: Presentation;
      try {
        const request = PresentationRequest.parse(wireRequest(input));
        const operations = request.operations();
        const contributions = operations.length
          ? new OperationCatalog(await installations(context)).capture(
              operations,
            )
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
        output: {
          content: [{ kind: "text", text: presentation.text() }],
          details: presentation.snapshot(),
        },
      };
    },
  );
  backend.tool(
    {
      name: CATALOG_TOOL,
      title: "Look up interface components and actions",
      description:
        "Read the components genui_present supports, or the plugin operations an interface can call.\n\n" +
        `Call it without arguments before your first genui_present call. It returns the A2UI ${A2UI_VERSION} message schema and the Flame catalog: its components, functions and rules.\n\n` +
        `Call it with kind \`operations\` to list the plugin methods that interface actions can call, ${PAGE_SIZE} per page; pass the returned next_offset as offset for the next page. Filter by installation_id, and by contribution within it. Add method with installation_id and contribution to read that method's input and output schemas instead. Copy installation_id, contribution and method exactly into genui_present's operations.\n\n` +
        "Looking up an operation neither runs it nor grants access.",
      inputSchema: {
        type: "object",
        properties: {
          kind: {
            type: "string",
            enum: ["catalog", "operations"],
            description:
              "Defaults to catalog for message schemas and components. Use operations to discover callable methods.",
          },
          installation_id: {
            type: "string",
            minLength: 1,
            description:
              "With kind `operations`, list only the methods of this plugin installation.",
          },
          contribution: {
            type: "string",
            minLength: 1,
            description:
              "With kind `operations`, list only the methods of this contribution. Requires installation_id.",
          },
          method: {
            type: "string",
            minLength: 1,
            description:
              "With kind `operations`, return this method's input and output schemas instead of a list. Requires installation_id and contribution.",
          },
          offset: {
            type: "integer",
            minimum: 0,
            description:
              "With kind `operations`, the index of the first method to list. Defaults to 0; pass the previous page's next_offset to continue.",
          },
        },
        additionalProperties: false,
      },
      effect: "safe",
    },
    async (context, input) => {
      const {
        kind = "catalog",
        installation_id: installationId,
        contribution,
        method,
        offset,
      } = input as {
        kind?: "catalog" | "operations";
        installation_id?: string;
        contribution?: string;
        method?: string;
        offset?: number;
      };
      const page = <T>(entries: T[]) => {
        const start = offset ?? 0;
        const end = start + PAGE_SIZE;
        return {
          entries: entries.slice(start, end),
          ...(end < entries.length ? { next_offset: end } : {}),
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
            "Method discovery requires installation_id and contribution; offset only pages an index.",
          );
        const operations = new OperationCatalog(await installations(context));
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
        output: {
          content: [{ kind: "text", text: JSON.stringify(catalog) }],
          details: catalog,
        },
      };
    },
  );
  return backend;
}
