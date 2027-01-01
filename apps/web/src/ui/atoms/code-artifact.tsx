import * as stylex from "@stylexjs/stylex";
import type { ReactNode, Ref } from "react";
import { CodeActions, CodeBody, CodeCaption, CodeFrame, type ArrivingCode } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { edge, prose, room, space } from "@flame/ui/tokens.stylex";
import { artifactMargin } from "@/ui/atoms/artifact-frame";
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

const previewButtonFocus = "button:focus-visible";
const previewFocus = `:has(> ${previewButtonFocus})`;

const styles = stylex.create({
  embedded: { [room.source]: "17rem" },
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
    padding: `calc(${space.s3} - ${edge.focusInset})`,
    [previewFocus]: {
      outline: edge.focusRing,
      outlineOffset: edge.focusRingInside,
    },
    [`${previewFocus} > ${previewButtonFocus}`]: { outline: "none" },
  },
});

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
      ref={sourceBodyRef}
      label={scrollLabel ?? t(plainOutput ? "message.code.textContent" : "message.code.content")}
      language={plainOutput ? "text" : lang === "svg" ? "xml" : lang}
      arriving={stream && arrivingCode(stream)}
      followsEnd={stream !== undefined}
    >
      {code}
    </CodeBody>
  );
  const place =
    scrollLabel !== undefined ? styles.embedded : plainOutput ? styles.output : artifactMargin;
  return (
    <CodeFrame
      ref={ref}
      bounded
      plane={isPreview ? "card" : "source"}
      dir="ltr"
      data-reading-focus="passage"
      tabIndex={-1}
      aria-busy={stream ? true : undefined}
      data-variant={isPreview ? "preview" : "code"}
      // A preview does not show its source.
      {...copiedAsCode(isPreview ? code : undefined)}
      actions={plainOutput && <CodeActions {...commands} />}
      className={stylex.props(place).className}
    >
      {!plainOutput && <CodeCaption {...commands} language={lang} wrappable={!isPreview} />}
      {body}
    </CodeFrame>
  );
}
