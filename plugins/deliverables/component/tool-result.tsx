import { useEffect, useMemo } from "react";
import {
  type ToolResultComponentProps,
  useContextState,
  useTranslator,
} from "@flame/component-sdk";
import { FileOutput } from "@flame/icons/react";
import {
  Button,
  GlanceRow,
  RecordExcerpt,
  RecordHeading,
  SkeletonList,
  useContentVisible,
  useInGlance,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { catalogs } from "./catalogs";
import type { MethodOutputs } from "./methods.generated";
import { bindDeliverableOperations } from "./operations";
import { DELIVERABLES_VIEW, encodeTarget } from "./targets";
import { useViewedRevision } from "./viewed-revision";
import { producedRevision } from "./produced-revision";

/** A result this card cannot read is left to the host's default rendering. */
export function DeliverableResult({
  context,
  locale,
}: ToolResultComponentProps) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const result = context.toolResult?.result;
  const produced = useMemo(() => {
    const revision =
      context.toolResult?.status === "ok" && producedRevision(result);
    if (!revision) {
      throw new Error("deliverables: a settled revision result is required");
    }
    return revision;
  }, [context.toolResult?.status, result]);
  const [description, setDescription] = useContextState<{
    revision: string;
    value?: MethodOutputs[typeof METHODS.describe];
  }>(context);
  const current =
    description?.revision === produced.id ? description : undefined;
  useEffect(() => {
    if (!visible || current) return;
    const attempt = new AbortController();
    const read = async () => {
      const operations = bindDeliverableOperations(context);
      const value = await operations.query(
        METHODS.describe,
        { id: produced.documentId, revision: produced.id },
        attempt.signal,
      );
      if (value.format !== produced.format) {
        throw new Error(
          "deliverables: result format differs from the retained revision",
        );
      }
      return value;
    };
    void read().then(
      (value) => {
        if (!attempt.signal.aborted) {
          setDescription({ revision: produced.id, value });
        }
      },
      () => {
        if (!attempt.signal.aborted) setDescription({ revision: produced.id });
      },
    );
    return () => attempt.abort();
  }, [context, current, produced, setDescription, visible]);
  const document = current?.value;
  const { viewed } = useViewedRevision(
    context,
    document ? produced.id : undefined,
  );
  const format = t(`format.${produced.format}`);
  const { views } = context;
  const open =
    views &&
    ((origin: HTMLElement) =>
      views.open(
        DELIVERABLES_VIEW,
        encodeTarget({ document: produced.documentId, revision: produced.id }),
        origin,
      ));
  if (useInGlance()) {
    return current ? (
      <GlanceRow
        icon={FileOutput}
        label={<bdi>{document?.title ?? format}</bdi>}
        title={document?.title}
        meta={document && format}
        onPress={open}
      />
    ) : (
      <SkeletonList variant="compact" count={1} label={t("common.loading")} />
    );
  }
  return (
    <article aria-label={t("link.result")}>
      <RecordHeading
        title={document ? <bdi>{document.title}</bdi> : format}
        description={
          document
            ? viewed === undefined
              ? format
              : `${format} · ${t(viewed ? "viewed.done" : "viewed.pending")}`
            : current
              ? t("link.descriptionUnavailable")
              : t("common.loading")
        }
        controls={
          open && (
            <Button
              aria-label={
                document
                  ? t("link.openNamed", { title: document.title })
                  : undefined
              }
              onClick={({ currentTarget }) => open(currentTarget)}
              variant="tertiary"
              size="sm"
            >
              {t("link.open")}
            </Button>
          )
        }
      />
      {document?.preview && (
        <bdi>
          <RecordExcerpt>{document.preview}</RecordExcerpt>
        </bdi>
      )}
    </article>
  );
}
