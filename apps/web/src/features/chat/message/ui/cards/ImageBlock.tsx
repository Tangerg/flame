import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useMemo, useState } from "react";
import { useT } from "@/lib/i18n/index";
import { ImagePreviewGallery } from "@/features/chat/message/ui/ImagePreviewGallery";
import { ImageNotice, ButtonPrimitive } from "@flame/ui";
import { inlineImageSize, isInlineImage } from "@/foundation/imageExport";
import { radius } from "@flame/ui/tokens.stylex";
const ib = stylex.create({
  frame: {
    display: "block",
    cursor: "zoom-in",
    overflow: "hidden",
    borderRadius: radius.card,
    borderWidth: 0,
    backgroundColor: "transparent",
    padding: 0,
  },
  image: {
    width: "auto",
    maxHeight: "calc(var(--spacing) * 64)",
    maxWidth: "100%",
    borderRadius: radius.card,
    objectFit: "contain",
  },
  unavailable: { marginBlock: 0 },
});

export function ImageBlock({ mime, data, blockNumber }: {
  mime: string;
  data: string;
  blockNumber?: number;
}) {
  const t = useT();
  const src = `data:${mime};base64,${data}`;
  const label = blockNumber === undefined
    ? t("message.image.previewTitle")
    : `${t("message.image.previewTitle")} ${blockNumber}`;
  const size = useMemo(() => inlineImageSize(src), [src]);
  const [failedSource, setFailedSource] = useState<string | null>(null);
  if (!isInlineImage(src) || failedSource === src)
    return <ImageNotice detail={t("message.image.unavailable")} styles={ib.unavailable} />;
  return (
    <ImagePreviewGallery
      item={{ src, alt: label, width: size?.width, height: size?.height }}
      trigger={(previewProps) => (
        <ButtonPrimitive
          type="button"
          aria-label={blockNumber === undefined ? t("message.image.view") : `${t("message.image.view")} ${blockNumber}`}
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
      )}
    />
  );
}
