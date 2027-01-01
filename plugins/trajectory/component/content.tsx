import { Fragment, useCallback, type ReactNode, type RefCallback } from "react";
import {
  failureText,
  imageLabels,
  codeLabels,
  SnapshotStatus,
  useRuntimeSnapshot,
  type SessionComponentContext,
  type Translate,
} from "@flame/component-sdk";
import { ansiText } from "@flame/component-sdk/recorded-result";
import type { Block, Content } from "@flame/runtime-client/wire";
import { isJSONObject, prettyJSON } from "@frame/sdk/json";
import {
  CodeBlock,
  AsyncImage,
  Facts,
  imageSizeFromBytes,
  Metadata,
  PanelSection,
  ReadingBlock,
  type Fact,
  useAsyncImage,
} from "@flame/ui";
import type { ObservationRow } from "./evidence";
import type { Formatters } from "./format";
import { answerText, blockText, itemText, toolInput } from "./recordedText";

function RecordedImage({
  context,
  content,
  t,
}: {
  context: SessionComponentContext;
  content: Content;
  t: Translate;
}) {
  const load = useCallback(
    async (source: Content, signal: AbortSignal) => {
      const bytes = await context.track(() =>
        context.runtime.content.read(source, signal),
      );
      return {
        blob: new Blob([bytes], { type: source.mediaType }),
        ...imageSizeFromBytes(bytes, source.mediaType),
      };
    },
    [context],
  );
  const image = useAsyncImage(content, load, context.signal);
  const unavailable = t("image.unavailable");
  return (
    <AsyncImage
      image={image}
      alt={t("image.alt", { mime: content.mediaType })}
      labels={{ ...imageLabels(t), loading: t("common.loading"), unavailable }}
      retry={{
        label: t("common.retry"),
        failed: unavailable,
        details: t("common.technicalDetails"),
        describe: (error) => failureText(error, t),
      }}
    />
  );
}

const isLine = (text: string) => text.length <= 200 && !text.includes("\n");

export function Reader({
  label,
  caption,
  json,
  bodyRef,
  t,
  children,
}: {
  label: string;
  caption?: string;
  json?: boolean;
  bodyRef?: RefCallback<HTMLDivElement>;
  t: Translate;
  children: string;
}) {
  return (
    <CodeBlock
      label={label}
      caption={caption}
      language={json ? "json" : undefined}
      sourceBodyRef={bodyRef}
      labels={codeLabels(t)}
    >
      {children}
    </CodeBlock>
  );
}

/** Short values line up as facts. A value with lines of its own gets a reader. */
function RecordedValue({
  title,
  value,
  t,
}: {
  title: string;
  value: unknown;
  t: Translate;
}) {
  if (!isJSONObject(value)) {
    return (
      <PanelSection title={title}>
        <Reader label={title} json t={t}>
          {prettyJSON(value)}
        </Reader>
      </PanelSection>
    );
  }
  const fields = Object.entries(value);
  if (!fields.length) return null;
  const facts: Fact[] = [];
  const readers: ReactNode[] = [];
  for (const [name, field] of fields) {
    const text =
      typeof field === "string" ? ansiText(field) : prettyJSON(field);
    if (isLine(text)) {
      facts.push([name, text]);
    } else {
      readers.push(
        <Reader
          key={name}
          label={name}
          caption={name}
          json={typeof field !== "string"}
          t={t}
        >
          {text}
        </Reader>,
      );
    }
  }
  return (
    <PanelSection title={title}>
      <Facts layout="rows" values={facts} />
      {readers}
    </PanelSection>
  );
}

function RecordedBlocks({
  blocks,
  label,
  output,
  context,
  t,
  fmt,
}: {
  blocks: readonly Block[];
  label: string;
  /** A tool's output keeps its own lines and spacing. */
  output?: boolean;
  context: SessionComponentContext;
  t: Translate;
  fmt: Formatters;
}) {
  return blocks.map((block, index) => {
    if (block.kind === "image") {
      return (
        <RecordedImage
          key={index}
          context={context}
          content={block.content}
          t={t}
        />
      );
    }
    const text = ansiText(blockText(block));
    if (!text) return null;
    return (
      <Fragment key={index}>
        {output && !isLine(text) ? (
          <Reader label={label} t={t}>
            {text}
          </Reader>
        ) : (
          <ReadingBlock label={label}>{text}</ReadingBlock>
        )}
        {block.kind === "excerpt" && (
          <Metadata>
            {t("evidence.excerpt", { size: fmt.size(block.content.bytes) })}
          </Metadata>
        )}
      </Fragment>
    );
  });
}

interface ModelAnswer {
  message?: { parts: readonly { text?: string }[] };
}

function answeredText(bytes: Uint8Array) {
  const answer = JSON.parse(new TextDecoder().decode(bytes)) as ModelAnswer;
  return answer.message?.parts.map(({ text = "" }) => text).join("") ?? "";
}

function RecordedAnswer({
  content,
  context,
  t,
}: {
  content: Content;
  context: SessionComponentContext;
  t: Translate;
}) {
  // A recorded answer never changes, so there is nothing to follow.
  const answer = useRuntimeSnapshot(
    context,
    [],
    async (signal) =>
      answeredText(await context.runtime.content.read(content, signal)),
    { subject: content.sha256 },
  );
  return (
    <>
      <SnapshotStatus snapshot={answer} failed={t("read.failed")} t={t} />
      {answer.value && (
        <ReadingBlock label={t("evidence.output")}>{answer.value}</ReadingBlock>
      )}
    </>
  );
}

export function RecordedContent({
  row,
  context,
  t,
  fmt,
}: {
  row: ObservationRow;
  context: SessionComponentContext;
  t: Translate;
  fmt: Formatters;
}) {
  if (row.kind === "modelCall") {
    return (
      row.call.response && (
        <RecordedAnswer content={row.call.response} context={context} t={t} />
      )
    );
  }
  if (row.kind !== "item") return null;
  const { body, kind } = row.item;
  const label = t(`item.${kind}`);
  const shared = { context, t, fmt };
  switch (body.type) {
    case "message":
      return <RecordedBlocks blocks={body.blocks} label={label} {...shared} />;
    case "question": {
      const values = body.resolution?.values;
      if (!values) {
        return <ReadingBlock label={label}>{itemText(body)}</ReadingBlock>;
      }
      return (
        <Facts
          layout="rows"
          values={body.fields.map(({ prompt }, index) => [
            prompt,
            answerText(values[index]!) || t("value.unanswered"),
          ])}
        />
      );
    }
    case "tool": {
      const input = toolInput(body);
      const output = t("evidence.output");
      return (
        <>
          {input !== undefined && (
            <RecordedValue title={t("evidence.input")} value={input} t={t} />
          )}
          {body.structured !== undefined ? (
            <RecordedValue title={output} value={body.structured} t={t} />
          ) : (
            (body.result?.length || body.resultRef) && (
              <PanelSection title={output}>
                <RecordedBlocks
                  blocks={body.result ?? []}
                  label={output}
                  output
                  {...shared}
                />
                {body.resultRef && (
                  <Metadata>
                    {t("evidence.stored", {
                      size: fmt.size(body.resultRef.bytes),
                    })}
                  </Metadata>
                )}
              </PanelSection>
            )
          )}
        </>
      );
    }
    default: {
      const text = itemText(body);
      return text && <ReadingBlock label={label}>{text}</ReadingBlock>;
    }
  }
}
