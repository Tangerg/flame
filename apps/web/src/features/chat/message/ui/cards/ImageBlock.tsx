import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useMemo, useState } from "react";
import { iconGlyph } from "@/ui/icons/index";
import { useT } from "@/lib/i18n/index";
import { ImagePreviewGallery } from "@/features/chat/message/ui/ImagePreviewGallery";
import { ImageNotice, ButtonPrimitive, RecordButton, RecordSummary } from "@flame/ui";
import { inlineImageSize, isInlineImage } from "@/lib/inlineImage";
import { radius } from "@flame/ui/tokens.stylex";
const ib = stylex.create({
  frame: {
    display: "block",
    maxInlineSize: {
      default: "100%",
      ":is([data-user-message-bubble] *)": "min(100%, calc(var(--spacing) * 44))",
    },
    cursor: "zoom-in",
    overflow: "hidden",
    borderRadius: radius.card,
    borderWidth: 0,
    backgroundColor: "transparent",
    padding: 0,
  },
  image: {
    display: "block",
    inlineSize: "auto",
    blockSize: "auto",
    maxBlockSize: {
      default: "calc(var(--spacing) * 64)",
      ":is([data-user-message-bubble] *)": "calc(var(--spacing) * 32)",
    },
    maxInlineSize: "100%",
    borderRadius: radius.card,
    objectFit: "contain",
  },
  unavailable: { marginBlock: 0 },
});

export function ImageBlock({
  mime,
  data,
  imageNumber,
  record,
}: {
  mime: string;
  data: string;
  imageNumber?: number;
  record?: boolean;
}) {
  const t = useT();
  const src = `data:${mime};base64,${data}`;
  const label = t("message.image.previewTitle");
  const viewLabel =
    imageNumber === undefined
      ? t("message.image.view")
      : t("message.image.viewNumbered", { index: imageNumber });
  const size = useMemo(() => inlineImageSize(src), [src]);
  const [failedSource, setFailedSource] = useState<string | null>(null);
  if (!isInlineImage(src) || failedSource === src)
    return <ImageNotice detail={t("message.image.unavailable")} styles={ib.unavailable} />;
  return (
    <ImagePreviewGallery
      item={{ src, alt: label, width: size?.width, height: size?.height }}
      trigger={(previewProps) =>
        record ? (
          <RecordButton {...previewProps}>
            <RecordSummary icon={iconGlyph("file-image")} title={viewLabel} size="sm" />
          </RecordButton>
        ) : (
          <ButtonPrimitive
            type="button"
            aria-label={viewLabel}
            {...previewProps}
            className={stylex.props(ib.frame).className}
          >
            <img
              src={src}
              alt={label}
              width={size?.width}
              height={size?.height}
              decoding="async"
              onError={() => setFailedSource(src)}
              className={clsx("media-edge", stylex.props(ib.image).className)}
            />
          </ButtonPrimitive>
        )
      }
    />
  );
}
