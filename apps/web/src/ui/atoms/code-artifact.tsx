import * as stylex from "@stylexjs/stylex";
import { useEffect, useState, type ReactNode, type Ref } from "react";
import { CodeActions, CodeBody, CodeCaption, CodeFrame } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { clsx } from "clsx";
import { edge, space, surface } from "@flame/ui/tokens.stylex";
import { artifactFrame } from "@/ui/atoms/artifact-frame";
import { reveal } from "@/ui/atoms/reveal";
import { useCodeActionLabels } from "@/ui/atoms/codeActionLabels";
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
  stream?: { view: RevealedText; offset: number };
}

const previewButtonFocus = 'button[data-message-image-preview-trigger="true"]:focus-visible';
const previewFocus = `:has(> ${previewButtonFocus})`;

const styles = stylex.create({
  embedded: { marginBlock: 0 },
  sourceFrame: {
    borderWidth: 0,
    backgroundColor: surface.surfaceSecondary,
  },
  outputFrame: {
    flexDirection: "row",
    alignItems: "flex-start",
    marginBlock: "calc(var(--prose-space) * 3)",
  },
  outputBody: {
    paddingBlockStart: `calc(${space.s3} - var(--focus-inset-edge))`,
    paddingBlockEnd: `calc(${space.s3} - var(--focus-inset-edge))`,
  },
  outputActions: {
    flexShrink: 0,
    paddingBlock: space.s2,
    paddingInlineEnd: space.s2,
  },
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
  useEffect(() => {
    const content = body?.firstElementChild;
    if (!live || !body || !content) return;
    let pinned = true;
    const observer = new ResizeObserver(() => {
      if (pinned) body.scrollTop = body.scrollHeight;
    });
    const release = () => {
      pinned = body.scrollHeight - body.clientHeight - body.scrollTop <= 1;
    };
    observer.observe(content);
    body.addEventListener("scroll", release, { passive: true });
    return () => {
      observer.disconnect();
      body.removeEventListener("scroll", release);
    };
  }, [live, body]);
  return setBody;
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
  const body = isPreview ? (
    <div data-slot="code-preview-body" data-focus-inset="" {...stylex.props(styles.previewBody)}>
      {preview}
    </div>
  ) : (
    <CodeBody
      ref={stream ? followTail : sourceBodyRef}
      label={scrollLabel ?? t(plainOutput ? "message.code.textContent" : "message.code.content")}
      language={plainOutput ? "text" : lang === "svg" ? "xml" : lang}
      styles={[scrollLabel !== undefined && styles.compact, plainOutput && styles.outputBody]}
    >
      {stream ? (
        <code className="stream-code">
          <StreamText text={code} offset={stream.offset} view={stream.view} code />
        </code>
      ) : (
        code
      )}
    </CodeBody>
  );
  return (
    <CodeFrame
      ref={ref}
      bounded
      dir="ltr"
      data-slot="code-block"
      aria-busy={stream ? true : undefined}
      data-focus-unit=""
      data-variant={isPreview ? "preview" : "code"}
      data-markdown-copy="code-block"
      data-markdown-copy-text={code}
      styles={[
        artifactFrame.frame,
        !isPreview && styles.sourceFrame,
        plainOutput && styles.outputFrame,
        scrollLabel !== undefined && styles.embedded,
      ]}
      className={clsx(
        "code-artifact",
        (isPreview || plainOutput) && stylex.props(reveal.host).className,
      )}
    >
      {plainOutput ? (
        <>
          {body}
          <CodeActions
            code={code}
            labels={{ ...labels, copy: t("message.code.copyText") }}
            copyable={copyable}
            data-markdown-copy="exclude"
            data-reveal="hover"
            className={stylex.props(styles.outputActions, reveal.shown).className}
          />
        </>
      ) : (
        <>
          <CodeCaption
            data-markdown-copy="exclude"
            language={lang}
            code={code}
            labels={labels}
            wrappable={!isPreview}
            copyable={copyable}
            copyReveal={
              isPreview
                ? { "data-reveal": "hover", className: stylex.props(reveal.shown).className ?? "" }
                : undefined
            }
          />
          {body}
        </>
      )}
    </CodeFrame>
  );
}
