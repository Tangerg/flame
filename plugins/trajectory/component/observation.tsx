import { useCallback, useEffect, useState } from "react";
import type { ReactNode, RefObject } from "react";
import type { Translate, SessionComponentContext } from "@flame/component-sdk";
import { Activity, Cpu, FileText, Server, Wrench } from "@flame/icons/react";
import type { Content } from "@flame/runtime-client/wire";
import { prettyJSON } from "@frame/sdk/json";
import {
  CodeBlock,
  Disclosure,
  EvidenceImage,
  ImageNotice,
  Facts,
  Metadata,
  RecordBody,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import type { ObservationRow } from "./evidence";
import { readable, statusTone } from "./recordFacts";
import { observationFindings } from "./findings";

export function title(
  row: ObservationRow,
  t: Translate,
  clock: Intl.DateTimeFormat,
) {
  const title =
    row.kind === "run"
      ? t("title.run", {
          provider: row.run.model.provider,
          model: row.run.model.model,
        })
      : row.kind === "invocation"
        ? t("title.model")
        : row.kind === "attempt"
          ? t("title.endpoint", {
              provider: row.attempt.actual.provider,
              model: row.attempt.actual.model,
            })
          : row.kind === "trace"
            ? row.trace.summary
            : row.item.body.type === "tool"
              ? row.item.body.tool.name
              : t(`item.${row.item.kind}`);
  const tone = statusTone(row);
  const { state: label, ordinary, approvalInline } = readable(row, t);
  return (
    <RecordSummary
      icon={
        row.kind === "run"
          ? Activity
          : row.kind === "invocation"
            ? Cpu
            : row.kind === "attempt"
              ? Server
              : row.kind === "item" && row.item.kind === "tool"
                ? Wrench
                : FileText
      }
      title={title}
      description={
        <RecordMeta>
          {row.kind === "run" && <code>{row.run.id}</code>}
          <time dateTime={row.trace.occurredAt}>
            {clock.format(new Date(row.trace.occurredAt))}
          </time>
          {approvalInline && <span>{approvalInline}</span>}
        </RecordMeta>
      }
      status={!ordinary && <RecordMeta tone={tone}>{label}</RecordMeta>}
    />
  );
}

function RecordedImage({
  context,
  content,
  t,
}: {
  context: SessionComponentContext;
  content: Content;
  t: Translate;
}) {
  const [image, setImage] = useState<{ ref: string; url?: string }>();
  useEffect(() => {
    const controller = new AbortController();
    let url: string | undefined;
    void context
      .track((signal) =>
        context.runtime.content.read(
          content,
          AbortSignal.any([controller.signal, signal]),
        ),
      )
      .then(
        (bytes) => {
          if (controller.signal.aborted || context.signal.aborted) return;
          url = URL.createObjectURL(
            new Blob([bytes], { type: content.mediaType }),
          );
          setImage({ ref: content.ref, url });
        },
        () => {
          if (!controller.signal.aborted) setImage({ ref: content.ref });
        },
      );
    return () => {
      controller.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [context, content]);
  const alt = t("image.alt", { mime: content.mediaType });
  if (image?.ref !== content.ref)
    return <Metadata>{t("status.reading")}</Metadata>;
  if (!image.url)
    return <ImageNotice label={alt} detail={t("image.unavailable")} />;
  return (
    <span onErrorCapture={() => setImage({ ref: content.ref })}>
      <EvidenceImage
        src={image.url}
        decoding="async"
        alt={alt}
        labels={{
          view: t("image.view"),
          close: t("image.close"),
          fit: t("image.fit"),
          zoomIn: t("image.zoomIn"),
          zoomOut: t("image.zoomOut"),
          description: t("image.description"),
        }}
      />
    </span>
  );
}

interface EvidenceScrollPosition {
  row: ObservationRow;
  left: number;
  top: number;
}

export interface ExpandedRecord {
  evidenceOpen: boolean;
  sourcePosition: RefObject<EvidenceScrollPosition | null>;
}

// A scroll position belongs to the record it was taken from, so returning to
// the same record restores it and opening another record starts at the top.
function useEvidenceScrollRestoration(
  recorded: ObservationRow,
  sourcePosition: RefObject<EvidenceScrollPosition | null> | undefined,
) {
  return useCallback(
    (node: HTMLDivElement | null) => {
      if (!node || !sourcePosition) return;
      const saved = sourcePosition.current;
      if (saved?.row === recorded)
        node.scrollTo({
          left: saved.left,
          top: saved.top,
          behavior: "instant",
        });
      return () => {
        if (node.isConnected && node.clientWidth && node.clientHeight)
          sourcePosition.current = {
            row: recorded,
            left: node.scrollLeft,
            top: node.scrollTop,
          };
      };
    },
    [recorded, sourcePosition],
  );
}

function recordedBody(
  row: ObservationRow,
  t: Translate,
  context: SessionComponentContext,
): ReactNode[] {
  if (row.kind !== "item") return [];
  const body = row.item.body;
  if (body.type === "message")
    return body.blocks.map((part, index) => {
      if (part.kind === "image")
        return (
          <RecordedImage
            key={index}
            context={context}
            content={part.content}
            t={t}
          />
        );
      const text =
        part.kind === "restricted"
          ? part.reason
          : part.kind === "attachment"
            ? (part.label ?? part.content.name ?? part.content.mediaType)
            : part.kind === "link"
              ? part.label + " " + part.url
              : part.text;
      return <RecordBody key={index}>{text}</RecordBody>;
    });
  const text =
    body.type === "prompt"
      ? body.prompt
      : body.type === "notice"
        ? body.message
        : body.type === "compaction"
          ? body.summary
          : body.type === "deferred"
            ? body.preview
            : body.type === "restricted"
              ? body.reason
              : undefined;
  return text ? [<RecordBody key="text">{text}</RecordBody>] : [];
}

export function Observation({
  row,
  context,
  t,
  occurred,
  expansion,
  onEvidenceOpenChange,
}: {
  row: ObservationRow;
  context: SessionComponentContext;
  t: Translate;
  occurred: Intl.DateTimeFormat;
  expansion?: ExpandedRecord;
  onEvidenceOpenChange: (open: boolean) => void;
}) {
  const sourcePosition = expansion?.sourcePosition;
  const sourceBodyRef = useEvidenceScrollRestoration(row, sourcePosition);
  const body = expansion ? recordedBody(row, t, context) : [];
  const { facts, notes } = observationFindings(row, t, (iso) => (
    <time dateTime={iso}>{occurred.format(new Date(iso))}</time>
  ));
  const raw = (
    <CodeBlock
      label={t("evidence.recorded")}
      language="json"
      sourceBodyRef={
        sourcePosition && (!body.length || expansion?.evidenceOpen)
          ? sourceBodyRef
          : undefined
      }
      labels={{
        copy: t("code.copy"),
        wrap: t("code.wrap"),
        unwrap: t("code.unwrap"),
      }}
    >
      {prettyJSON(row)}
    </CodeBlock>
  );
  return (
    <>
      <Metadata>{row.trace.summary}</Metadata>
      {row.kind !== "trace" && <Metadata>{t("evidence.related")}</Metadata>}
      <Facts values={facts} />
      {notes.map((note, index) => (
        <Metadata key={index}>{note}</Metadata>
      ))}
      {body.length ? (
        <Disclosure
          open={expansion?.evidenceOpen ?? false}
          onOpenChange={onEvidenceOpenChange}
        >
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("evidence.recorded")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>{raw}</Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      ) : (
        raw
      )}
      {body}
    </>
  );
}
