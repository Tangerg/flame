import { useEffect, useMemo } from "react";
import {
  type PluginComponentProps,
  useContextState,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  RecordBody,
  RecordHeading,
  useContentVisible,
} from "@flame/ui";
import { z } from "zod/v4";
import { formatSchema } from "../contracts/content";
import { METHODS } from "../contracts/methods";
import { catalogs } from "./catalogs";
import type { MethodOutputs } from "./methods.generated";
import { bindDeliverableOperations } from "./operations";
import { DELIVERABLES_VIEW, encodeTarget } from "./targets";
import { useViewedRevision } from "./viewed-revision";

// The model's text result for a command that produced a revision: the
// revision summary the backend's model projection writes.
const id = z.string().regex(/^[a-f0-9]{64}$/u);
const producedSchema = z.object({
  value: z.object({
    id,
    documentId: id,
    operation: z.enum([
      "create",
      "import",
      "copy",
      "edit",
      "recalculate",
      "restore",
    ]),
    format: formatSchema,
  }),
});

// A result this card cannot read is left to the host's default rendering.
export function DeliverableResult({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const result = context.toolResult?.result;
  const produced = useMemo(() => {
    if (context.toolResult?.status !== "ok" || typeof result !== "string")
      throw new Error("deliverables: a settled successful result is required");
    return producedSchema.parse(JSON.parse(result)).value;
  }, [context.toolResult?.status, result]);
  const source = context.toolResult?.source?.ref;
  const installation = context.binding?.installationId;
  const canRead =
    installation !== undefined &&
    (source?.type !== "mcp" ||
      source.installationId === undefined ||
      source.installationId === installation);
  const [description, setDescription] = useContextState<{
    revision: string;
    value?: MethodOutputs[typeof METHODS.describe];
  }>(context);
  const current =
    description?.revision === produced.id ? description : undefined;
  useEffect(() => {
    if (!canRead || !visible || current) return;
    const attempt = new AbortController();
    const read = async () => {
      const operations = bindDeliverableOperations(context);
      const value = await operations.query(
        METHODS.describe,
        { id: produced.documentId, revision: produced.id },
        attempt.signal,
      );
      if (value.format !== produced.format)
        throw new Error(
          "deliverables: result format differs from the retained revision",
        );
      return value;
    };
    void read().then(
      (value) => {
        if (!attempt.signal.aborted)
          setDescription({ revision: produced.id, value });
      },
      () => {
        if (!attempt.signal.aborted) setDescription({ revision: produced.id });
      },
    );
    return () => attempt.abort();
  }, [canRead, context, current, produced, setDescription, visible]);
  const document = current?.value;
  const { viewed } = useViewedRevision(context, document ? produced.id : undefined);
  const format = t(`format.${produced.format}`);
  const views = context.views;
  return (
    <article aria-label={t("link.result")}>
      <RecordHeading
        title={document ? <bdi>{document.title}</bdi> : format}
        description={
          document
            ? viewed === undefined
              ? format
              : `${format} · ${t(viewed ? "viewed.done" : "viewed.pending")}`
            : !canRead || current
              ? t("link.descriptionUnavailable")
              : t("reading")
        }
        actions={
          views &&
          canRead && (
            <Button
              size="sm"
              variant="soft"
              aria-label={
                document
                  ? t("link.openNamed", { title: document.title })
                  : undefined
              }
              onClick={(event) =>
                views.open(
                  DELIVERABLES_VIEW,
                  encodeTarget({
                    document: produced.documentId,
                    revision: produced.id,
                  }),
                  event.currentTarget,
                )
              }
            >
              {t("link.open")}
            </Button>
          )
        }
      />
      {document?.preview && (
        <RecordBody>
          <bdi>{document.preview}</bdi>
        </RecordBody>
      )}
    </article>
  );
}
