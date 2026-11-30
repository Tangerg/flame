import * as stylex from "@stylexjs/stylex";
import { useMemo, useState } from "react";
import { clsx } from "clsx";
import { useT } from "@/lib/i18n/index";

import { ImagePreviewGallery } from "@/features/chat/message/ui/ImagePreviewGallery";
import { ImageNotice, ButtonPrimitive } from "@flame/ui";
import { radius, space } from "@flame/ui/tokens.stylex";
import { inlineImageSize, isInlineImage } from "@/foundation/imageExport";
const mi = stylex.create({
  trigger: {
    marginBlock: space.s3,
    display: "inline-block",
    borderWidth: 0,
    backgroundColor: "transparent",
    borderRadius: radius.card,
    padding: 0,
    verticalAlign: "top",
    cursor: "zoom-in",
  },
  paragraph: { marginBlock: 0 },
  wide: { maxWidth: "100%" },
  measured: { maxWidth: "min(100%, 44rem)" },
  image: {
    display: "block",
    height: "auto",
    maxHeight: "calc(var(--spacing) * 50)",
    maxWidth: "100%",
    borderRadius: radius.card,
    objectFit: "contain",
  },
});

interface Props {
  src?: string;
  alt?: string;
  title?: string;
  layout?: "inline" | "paragraph";
  linked?: boolean;
}

export function MarkdownImage({
  src = "",
  alt = "",
  title,
  layout = "inline",
  linked = false,
}: Props) {
  const t = useT();
  const size = useMemo(() => inlineImageSize(src), [src]);
  const [failedSource, setFailedSource] = useState<string | null>(null);
  const unavailable = !isInlineImage(src) || failedSource === src;
  const paragraphStyles = layout === "paragraph" && mi.paragraph;

  if (unavailable) {
    return (
      <ImageNotice
        label={alt}
        detail={t("message.image.unavailable")}
        title={title}
        styles={paragraphStyles}
      />
    );
  }

  if (linked) {
    return (
      <img
        src={src}
        alt={alt}
        title={title}
        width={size?.width}
        height={size?.height}
        decoding="async"
        onError={() => setFailedSource(src)}
        className={clsx(
          "media-edge",
          stylex.props(mi.image, layout === "paragraph" ? mi.wide : mi.measured).className,
        )}
      />
    );
  }

  const previewLabel = alt || title || t("message.image.preview");
  return (
    <ImagePreviewGallery
      item={{ src, alt, title, width: size?.width, height: size?.height }}
      trigger={(previewProps) => (
        <ButtonPrimitive
          type="button"
          aria-label={previewLabel}
          {...previewProps}
          className={
            stylex.props(
              mi.trigger,
              layout === "paragraph" ? mi.wide : mi.measured,
              paragraphStyles,
            ).className
          }
        >
          <img
            src={src}
            alt={alt}
            title={title}
            width={size?.width}
            height={size?.height}
            decoding="async"
            onError={() => setFailedSource(src)}
            className={clsx("media-edge", stylex.props(mi.image).className)}
          />
        </ButtonPrimitive>
      )}
    />
  );
}
