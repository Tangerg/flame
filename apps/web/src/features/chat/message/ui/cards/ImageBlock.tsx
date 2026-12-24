import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useMemo, useState } from "react";
import { useT } from "@/lib/i18n/index";
import { ImagePreviewGallery } from "@/features/chat/message/ui/ImagePreviewGallery";
import { ImageNotice, ButtonPrimitive } from "@flame/ui";
import { inlineImageSize, isInlineImage } from "@/lib/inlineImage";
import { radius } from "@flame/ui/tokens.stylex";

const TILE = "calc(var(--spacing) * 14)";

const ib = stylex.create({
  frame: {
    display: "block",
    maxInlineSize: "100%",
    cursor: "zoom-in",
    overflow: "hidden",
    borderRadius: radius.card,
    borderWidth: 0,
    backgroundColor: "transparent",
    padding: 0,
  },
  smallFrame: { maxInlineSize: "min(100%, calc(var(--spacing) * 60))" },
  tileFrame: { borderRadius: "var(--composer-attachment-radius)" },
  image: {
    display: "block",
    inlineSize: "auto",
    blockSize: "auto",
    maxBlockSize: "calc(var(--spacing) * 64)",
    maxInlineSize: "100%",
    borderRadius: "inherit",
    objectFit: "contain",
  },
  smallImage: { maxBlockSize: "calc(var(--spacing) * 36)" },
  tileImage: { inlineSize: TILE, blockSize: TILE, objectFit: "cover" },
  unavailable: { marginBlock: 0 },
});

export function ImageBlock({
  mime,
  data,
  name,
  size: shown,
}: {
  mime: string;
  data: string;
  name: string;
  size?: "small" | "tile";
}) {
  const t = useT();
  const src = `data:${mime};base64,${data}`;
  const size = useMemo(() => inlineImageSize(src), [src]);
  const [failedSource, setFailedSource] = useState<string | null>(null);
  if (!isInlineImage(src) || failedSource === src)
    return <ImageNotice detail={t("message.image.unavailable")} styles={ib.unavailable} />;
  return (
    <ImagePreviewGallery
      item={{ src, alt: name, width: size?.width, height: size?.height }}
      trigger={(previewProps) => (
        <ButtonPrimitive
          type="button"
          aria-label={t("message.image.view", { name })}
          {...previewProps}
          {...stylex.props(
            ib.frame,
            shown === "small" && ib.smallFrame,
            shown === "tile" && ib.tileFrame,
          )}
        >
          <img
            src={src}
            alt={name}
            width={size?.width}
            height={size?.height}
            decoding="async"
            onError={() => setFailedSource(src)}
            className={clsx(
              "media-edge",
              stylex.props(
                ib.image,
                shown === "small" && ib.smallImage,
                shown === "tile" && ib.tileImage,
              ).className,
            )}
          />
        </ButtonPrimitive>
      )}
    />
  );
}
