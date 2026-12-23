import {
  Fragment,
  useEffect,
  useState,
  type ReactNode,
  type RefCallback,
} from "react";
import type { SessionComponentContext, Translate } from "@flame/component-sdk";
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
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { ObservationRow } from "./evidence";
import type { Formatters } from "./format";
import { blockText, itemText } from "./recordedText";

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
      labels={{
        copy: t("code.copy"),
        wrap: t("code.wrap"),
        unwrap: t("code.unwrap"),
      }}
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
  if (row.kind === "invocation")
    return (
      row.call.observedText && (
        <RecordedProse label={t("evidence.output")}>
          {row.call.observedText}
        </RecordedProse>
      )
    );
  if (row.kind !== "item") return null;
  const { body, kind } = row.item;
  const label = t(`item.${kind}`);
  const shared = { context, t, fmt };
  switch (body.type) {
    case "message":
      return <RecordedBlocks blocks={body.blocks} label={label} {...shared} />;
    case "prompt":
      return (
        <>
          <RecordedProse label={label}>{body.prompt}</RecordedProse>
          <RecordedBlocks
            blocks={body.result ?? []}
            label={label}
            {...shared}
          />
        </>
      );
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
