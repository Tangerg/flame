import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useState, type ReactNode, type Ref } from "react";
import {
  ARTIFACT_SURFACE,
  CodeActions,
  CodeBody,
  CodeCaption,
  CodeFrame,
  onResize,
  type ArrivingCode,
} from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { edge, prose, space } from "@flame/ui/tokens.stylex";
import { artifactFrame } from "@/ui/atoms/artifact-frame";
import { useCodeActionLabels } from "@/ui/atoms/codeActionLabels";
import { copiedAsCode, notCopied } from "@/ui/atoms/excerpt";
import { StreamText } from "@/ui/atoms/stream-text";
import type { RevealedText } from "@/ui/atoms/stream-reveal";
interface Props {
  lang: string;
  code: string;
  preview?: ReactNode;
  scrollLabel?: string;
  copyable?: boolean;
  ref?: Ref<HTMLDivElement>;
  sourceBodyRef?: Ref<HTMLDivElement>;
  /** What is coming in while it is written, and where in the text the code begins. */
  stream?: { arrivals: RevealedText["arrivals"]; offset: number };
}

const previewButtonFocus = 'button[data-message-image-preview-trigger="true"]:focus-visible';
const previewFocus = `:has(> ${previewButtonFocus})`;

const styles = stylex.create({
  embedded: { marginBlock: 0 },
  output: { marginBlock: `calc(${prose.step} * 3)` },
  previewBody: {
    display: "grid",
    minHeight: 0,
    maxHeight: "calc(15lh + 24px)",
    placeItems: "center",
    overflow: "auto",
    // Clip the scrolling image before it reaches the inset focus ring.
    borderWidth: edge.focusInset,
    borderStyle: "solid",
    borderColor: "transparent",
    padding: `calc(${space.s3} - var(--focus-inset-edge))`,
    [previewFocus]: {
      outline: "var(--focus-ring)",
      outlineOffset: "var(--focus-inset-offset)",
    },
    [`${previewFocus} > ${previewButtonFocus}`]: { outline: "none" },
  },
  compact: { maxHeight: "calc(var(--spacing) * 60)" },
});

// A capped block would otherwise stream its newest lines below its fold.
// The reader releases the tail by scrolling away from it.
function useStreamTail(live: boolean) {
  const [body, setBody] = useState<HTMLDivElement | null>(null);
  useLayoutEffect(() => {
    const content = body?.firstElementChild;
    if (!live || !body || !content) return;
    let pinned = true;
    const follow = () => {
      if (pinned) body.scrollTop = body.scrollHeight;
    };
    const release = () => {
      pinned = body.scrollHeight - body.clientHeight - body.scrollTop <= 1;
    };
    const stop = onResize([content], () => follow);
    body.addEventListener("scroll", release, { passive: true });
    return () => {
      stop();
      body.removeEventListener("scroll", release);
      // The last line comes in with the end.
      follow();
    };
  }, [live, body]);
  return setBody;
}

/** The words of the code that are still coming in. */
function arrivingCode({
  arrivals,
  offset,
}: NonNullable<Props["stream"]>): ArrivingCode | undefined {
  const [first] = arrivals;
  return (
    first && {
      from: first.start - offset,
      draw: (text, at) => <StreamText text={text} offset={offset + at} arrivals={arrivals} />,
    }
  );
}

export function CodeArtifact({
  lang,
  code,
  preview,
  scrollLabel,
  copyable = true,
  ref,
  sourceBodyRef,
  stream,
}: Props) {
  const labels = useCodeActionLabels();
  const t = useT();
  const followTail = useStreamTail(stream !== undefined);
  const isPreview = preview !== undefined;
  const plainOutput = !isPreview && (lang === "text" || lang === "plaintext" || lang === "txt");
  const commands = {
    ...notCopied,
    // Code that goes on is still the code that was copied.
    code: () => code,
    copyable,
    labels: plainOutput ? { ...labels, copy: t("message.code.copyText") } : labels,
  };
  const body = isPreview ? (
    <div data-slot="code-preview-body" data-focus-inset="" {...stylex.props(styles.previewBody)}>
      {preview}
    </div>
  ) : (
    <CodeBody
      ref={stream ? followTail : sourceBodyRef}
      label={scrollLabel ?? t(plainOutput ? "message.code.textContent" : "message.code.content")}
      language={plainOutput ? "text" : lang === "svg" ? "xml" : lang}
      arriving={stream && arrivingCode(stream)}
      styles={scrollLabel !== undefined && styles.compact}
    >
      {code}
    </CodeBody>
  );
  return (
    <CodeFrame
      ref={ref}
      bounded
      dir="ltr"
      data-reading-focus="passage"
      tabIndex={-1}
      aria-busy={stream ? true : undefined}
      data-variant={isPreview ? "preview" : "code"}
      // A preview does not show its source.
      {...copiedAsCode(isPreview ? code : undefined)}
      styles={[
        artifactFrame.frame,
        !isPreview && ARTIFACT_SURFACE.source,
        plainOutput && styles.output,
        scrollLabel !== undefined && styles.embedded,
      ]}
      actions={plainOutput && <CodeActions {...commands} />}
    >
      {!plainOutput && <CodeCaption {...commands} language={lang} wrappable={!isPreview} />}
      {body}
    </CodeFrame>
  );
}
