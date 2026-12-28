import {
  Fragment,
  useEffect,
  useState,
  type ReactNode,
  type RefCallback,
} from "react";
import {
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
  EvidenceImage,
  Facts,
  ImageNotice,
  Metadata,
  PanelSection,
  RecordBody,
  ScrollFrame,
  type Fact,
  SkeletonText,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { ObservationRow } from "./evidence";
import type { Formatters } from "./format";
import { answerText, blockText, itemText } from "./recordedText";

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
    return <SkeletonText label={t("common.loading")} />;
  if (!image.url)
    return <ImageNotice label={alt} detail={t("image.unavailable")} />;
  return (
    <span onErrorCapture={() => setImage({ ref: content.ref })}>
      <EvidenceImage
        src={image.url}
        decoding="async"
        alt={alt}
        labels={imageLabels(t)}
      />
    </span>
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
  if (!isJSONObject(value))
    return (
      <PanelSection title={title}>
        <Reader label={title} json t={t}>
          {prettyJSON(value)}
        </Reader>
      </PanelSection>
    );
  const fields = Object.entries(value);
  if (!fields.length) return null;
  const facts: Fact[] = [];
  const readers: ReactNode[] = [];
  for (const [name, field] of fields) {
    const text =
      typeof field === "string" ? ansiText(field) : prettyJSON(field);
    if (isLine(text)) facts.push([name, text]);
    else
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
  return (
    <PanelSection title={title}>
      {facts.length > 0 && <Facts layout="rows" values={facts} />}
      {readers}
    </PanelSection>
  );
}

/** Words read as text. Many of them scroll in place, so what follows stays near. */
function RecordedProse({
  label,
  children,
}: {
  label: string;
  children: string;
}) {
  const body = <RecordBody>{children}</RecordBody>;
  if (isLine(children)) return body;
  return (
    <ScrollFrame
      role="region"
      aria-label={label}
      style={{
        maxHeight: "min(24rem, 60vh)",
        paddingInlineEnd: token.space.s3,
      }}
    >
      {body}
    </ScrollFrame>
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
    if (block.kind === "image")
      return (
        <RecordedImage
          key={index}
          context={context}
          content={block.content}
          t={t}
        />
      );
    const text = ansiText(blockText(block));
    if (!text) return null;
    return (
      <Fragment key={index}>
        {output && !isLine(text) ? (
          <Reader label={label} t={t}>
            {text}
          </Reader>
        ) : (
          <RecordedProse label={label}>{text}</RecordedProse>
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
        <RecordedProse label={t("evidence.output")}>
          {answer.value}
        </RecordedProse>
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
  if (row.kind === "modelCall")
    return (
      row.call.response && (
        <RecordedAnswer content={row.call.response} context={context} t={t} />
      )
    );
  if (row.kind !== "item") return null;
  const { body, kind } = row.item;
  const label = t(`item.${kind}`);
  const shared = { context, t, fmt };
  switch (body.type) {
    case "message":
      return <RecordedBlocks blocks={body.blocks} label={label} {...shared} />;
    case "question": {
      const values = body.resolution?.values;
      if (!values)
        return <RecordedProse label={label}>{itemText(body)}</RecordedProse>;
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
      const output = t("evidence.output");
      return (
        <>
          {body.arguments !== undefined && (
            <RecordedValue
              title={t("evidence.input")}
              value={body.arguments}
              t={t}
            />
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
      return text && <RecordedProse label={label}>{text}</RecordedProse>;
    }
  }
}
