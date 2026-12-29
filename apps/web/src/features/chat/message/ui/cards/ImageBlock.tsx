import * as stylex from "@stylexjs/stylex";
import { useMemo, useState } from "react";
import { useT } from "@/lib/i18n/index";
import { ImagePreviewGallery } from "@/features/chat/message/ui/ImagePreviewGallery";
import { AttachmentImage, ImageNotice } from "@flame/ui";
import { inlineImageSize, isInlineImage } from "@/lib/inlineImage";

const ib = stylex.create({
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
  if (!isInlineImage(src) || failedSource === src) {
    return <ImageNotice detail={t("message.image.unavailable")} styles={ib.unavailable} />;
  }
  const image = { src, alt: name, width: size?.width, height: size?.height };
  return (
    <ImagePreviewGallery
      item={image}
      trigger={(previewProps) => (
        <AttachmentImage
          {...previewProps}
          image={image}
          size={shown}
          aria-label={t("message.image.view", { name })}
          onImageError={() => setFailedSource(src)}
        />
      )}
    />
  );
}
