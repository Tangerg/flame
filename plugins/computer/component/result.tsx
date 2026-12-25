import { useMemo, useState, type ReactNode } from "react";
import {
  codeLabels,
  imageLabels,
  SnapshotStatus,
  useRuntimeSnapshot,
  type Translate,
} from "@flame/component-sdk";
import {
  formatJSONText,
  isJSONObject,
  parseJSON,
  projectNumber,
  stringifyJSON,
  type JSONNumber,
} from "@frame/sdk/json";
import {
  CodeBlock,
  Disclosure,
  EvidenceImage,
  Facts,
  formatMoment,
  ImageNotice,
  imageSizeFromBase64,
  Link,
  Notice,
  RecordBody,
  RecordGroup,
  RecordMeta,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { formatMinutes } from "./control";
import { refusalText } from "./refusal";
import type { OperationRecord } from "./types";
import type { View } from "./useComputer";

export function Source({
  value,
  label,
  language,
  t,
}: {
  value: string;
  label: string;
  language?: string;
  t: Translate;
}) {
  return (
    <CodeBlock
      label={label}
      caption={label}
      language={language}
      labels={codeLabels(t, t("copy"))}
    >
      {value}
    </CodeBlock>
  );
}

/** Media are shown as what they are. As text they would bury everything else. */
const MEDIA_TEXT = /"([A-Za-z0-9+/]{48})[A-Za-z0-9+/=]{2000,}"/g;

export function JSONSource({
  value,
  ...source
}: {
  value: string;
  label: string;
  t: Translate;
}) {
  const text = useMemo(
    () => formatJSONText(value.replace(MEDIA_TEXT, '"$1…"')),
    [value],
  );
  return <Source {...source} value={text} language="json" />;
}

export function TechnicalDetails({
  open,
  children,
  t,
}: {
  /** There is nothing else to see. */
  open?: boolean;
  children: ReactNode;
  t: Translate;
}) {
  return (
    <Disclosure defaultOpen={open}>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("common.technicalDetails")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>{children}</Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function externalURL(value: string): string | undefined {
  try {
    const url = new URL(value);
    if (
      !["https:", "http:"].includes(url.protocol) ||
      url.username ||
      url.password
    )
      return undefined;
    return url.href;
  } catch {
    return undefined;
  }
}

const MEDIA = new Map<unknown, "image" | "audio">([
  ["image/png", "image"],
  ["image/jpeg", "image"],
  ["image/webp", "image"],
  ["image/gif", "image"],
  ["audio/wav", "audio"],
  ["audio/x-wav", "audio"],
  ["audio/mpeg", "audio"],
  ["audio/mp3", "audio"],
  ["audio/ogg", "audio"],
  ["audio/webm", "audio"],
  ["audio/mp4", "audio"],
  ["audio/flac", "audio"],
]);

function mediaOf(mimeType: unknown, encoded: unknown) {
  const kind = MEDIA.get(mimeType);
  if (!kind || typeof encoded !== "string") return undefined;
  const data = encoded.replace(/[\r\n]/g, "");
  return /^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{4}|[A-Za-z0-9+/]{3}=|[A-Za-z0-9+/]{2}==)$/.test(
    data,
  )
    ? { kind, data, src: `data:${String(mimeType)};base64,${data}` }
    : undefined;
}

function Media({
  value: { kind, data, src },
  t,
}: {
  value: NonNullable<ReturnType<typeof mediaOf>>;
  t: Translate;
}) {
  const [failed, setFailed] = useState(false);
  const size = useMemo(
    () => (kind === "image" ? imageSizeFromBase64(data) : undefined),
    [kind, data],
  );
  const label = t(`result.${kind}`);
  if (failed && kind === "audio")
    return <Notice>{t("result.audioUnavailable")}</Notice>;
  if (failed)
    return <ImageNotice label={label} detail={t("result.imageUnavailable")} />;
  return (
    <span onErrorCapture={() => setFailed(true)}>
      {kind === "image" ? (
        <EvidenceImage
          src={src}
          width={size?.width}
          height={size?.height}
          decoding="async"
          alt={label}
          labels={imageLabels(t)}
        />
      ) : (
        <audio
          controls
          preload="metadata"
          src={src}
          aria-label={label}
          style={{ maxWidth: "100%" }}
        />
      )}
    </span>
  );
}

const text = (value: unknown) =>
  typeof value === "string" && value.trim() ? value : undefined;

function ResourceLink({
  uri,
  title = uri,
  description,
}: {
  uri: string;
  title?: string;
  description?: string;
}) {
  const href = externalURL(uri);
  return (
    <div>
      <RecordBody>
        {href ? (
          <Link href={href} target="_blank" rel="noopener noreferrer">
            {title}
            <Link.Icon />
          </Link>
        ) : (
          title
        )}
      </RecordBody>
      {description && <RecordMeta>{description}</RecordMeta>}
      {title !== uri && <RecordMeta>{uri}</RecordMeta>}
    </div>
  );
}

/** One thing that an operation gave back, as MCP describes it. */
function Content({ value, t }: { value: unknown; t: Translate }) {
  if (isJSONObject(value)) {
    const { type, uri, resource } = value;
    if (type === "text" && typeof value.text === "string")
      return (
        value.text && (
          <Source value={value.text} label={t("result.output")} t={t} />
        )
      );
    const media = mediaOf(value.mimeType, value.data);
    if (media && media.kind === type) return <Media value={media} t={t} />;
    if (type === "resource_link" && typeof uri === "string")
      return (
        <ResourceLink
          uri={uri}
          title={text(value.title) ?? text(value.name)}
          description={text(value.description)}
        />
      );
    if (type === "resource" && isJSONObject(resource)) {
      const name = text(resource.uri);
      if (typeof resource.text === "string")
        return (
          <Source
            value={resource.text}
            label={name ?? t("result.output")}
            t={t}
          />
        );
      const media = mediaOf(resource.mimeType, resource.blob);
      if (media)
        return (
          <div>
            <Media value={media} t={t} />
            {name && <RecordMeta>{name}</RecordMeta>}
          </div>
        );
    }
  }
  return (
    <JSONSource value={stringifyJSON(value)} label={t("result.data")} t={t} />
  );
}

/** What the plugin records of an operation once it has ended. */
type Outcome =
  | { readonly failure: { readonly code: string; readonly message: string } }
  | { readonly value: unknown };

interface EngineResult {
  readonly isError?: boolean;
  readonly content?: readonly unknown[];
  readonly structuredContent?: unknown;
}

function engineResultOf({ kind, method }: OperationRecord, value: unknown) {
  if (kind === "tool") return { result: value as EngineResult };
  if (method === METHODS.execute)
    return value as { result: EngineResult; cleanup: string };
  return undefined;
}

function parsed(source: unknown): Record<string, unknown> {
  try {
    const value = typeof source === "string" ? parseJSON(source) : source;
    return isJSONObject(value) ? value : {};
  } catch {
    return {};
  }
}

/** What was asked for, where the name of the operation does not say it all. */
function requestOf(
  { method, inputJSON }: OperationRecord,
  { locale, t }: Pick<View, "locale" | "t">,
) {
  const input = parsed(inputJSON);
  if (method === METHODS.open)
    return {
      fact: [
        t("open.duration"),
        formatMinutes(locale, projectNumber(input.leaseSeconds as JSONNumber)),
      ] as const,
    };
  if (method === METHODS.reply) {
    const { action, _meta } = parsed(input.responseJSON);
    const scope = parsed(_meta).persist;
    return {
      fact: [
        t("approval.answer"),
        t(`approval.${String(scope ?? action)}`),
      ] as const,
    };
  }
  // The agent's tool names its arguments; a manual run sends them as text.
  const { code } = parsed(input.argumentsJSON ?? input.arguments);
  return typeof code === "string" ? { code } : undefined;
}

function OperationRecordView({
  record,
  running,
  withoutCode,
  view,
}: {
  record: OperationRecord;
  running?: boolean;
  withoutCode?: boolean;
  view: View;
}) {
  const { locale, t } = view;
  const { inputJSON, invocationJSON, outcomeJSON } = record;
  const outcome = useMemo(
    () =>
      outcomeJSON === undefined
        ? undefined
        : (parseJSON(outcomeJSON) as Outcome),
    [outcomeJSON],
  );
  const refused = outcome && "failure" in outcome ? outcome.failure : undefined;
  const engine =
    outcome && "value" in outcome
      ? engineResultOf(record, outcome.value)
      : undefined;
  const result = engine?.result;
  const request = requestOf(record, view);
  const unknown = !outcome && !running;
  return (
    <RecordGroup>
      {unknown && <Notice status="warning">{t("result.unknown")}</Notice>}
      {refused && (
        <Notice status="danger" title={t("result.refused")}>
          {refusalText(refused, t)}
        </Notice>
      )}
      {result?.isError && <Notice status="danger">{t("result.failed")}</Notice>}
      {engine && "cleanup" in engine && engine.cleanup === "unconfirmed" && (
        <Notice status="warning">{t("result.cleanup")}</Notice>
      )}
      {result?.content?.map((item, index) => (
        <Content key={index} value={item} t={t} />
      ))}
      {result?.structuredContent !== undefined && (
        <JSONSource
          value={stringifyJSON(result.structuredContent)}
          label={t("result.data")}
          t={t}
        />
      )}
      {request?.code && !withoutCode && (
        <Source
          value={request.code}
          label={t("code")}
          language="javascript"
          t={t}
        />
      )}
      {request?.fact && <Facts layout="rows" values={[request.fact]} />}
      <TechnicalDetails
        open={!unknown && !refused && !result && !request}
        t={t}
      >
        <Facts
          layout="rows"
          values={[
            [t("tech.operation"), record.id],
            [t("tech.method"), record.method],
            [
              t("tech.time"),
              <time key="time" dateTime={record.admittedAt}>
                {formatMoment(locale, record.admittedAt, "second")}
              </time>,
            ],
            [
              t("tech.dispatched"),
              t(record.dispatched ? "approval.yes" : "approval.no"),
            ],
          ]}
        />
        <JSONSource value={inputJSON} label={t("tech.input")} t={t} />
        <JSONSource value={invocationJSON} label={t("tech.caller")} t={t} />
        {outcomeJSON !== undefined && (
          <JSONSource value={outcomeJSON} label={t("tech.outcome")} t={t} />
        )}
      </TechnicalDetails>
    </RecordGroup>
  );
}

/** What an operation did, read when it is asked for and again once it has ended. */
export function OperationDetails({
  id,
  settled,
  view,
  ...shown
}: {
  id: string;
  settled: boolean;
  /** It may still come to a result. */
  running?: boolean;
  /** The code stands beside it already. */
  withoutCode?: boolean;
  view: View;
}) {
  const { context, operations, t } = view;
  const record = useRuntimeSnapshot<OperationRecord>(
    context,
    [],
    (signal) => operations.query(METHODS.result, { id }, signal),
    `${id} ${settled}`,
  );
  return (
    <>
      <SnapshotStatus snapshot={record} failed={t("result.unread")} t={t} />
      {record.value && (
        <OperationRecordView {...shown} record={record.value} view={view} />
      )}
    </>
  );
}
