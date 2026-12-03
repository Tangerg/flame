import { imageSizeFromBase64, type PixelSize } from "@flame/ui";

const INLINE_IMAGE = /^data:image\/(?:avif|gif|jpeg|jpg|png|svg\+xml|webp)(?:;[^,]*)?,/i;

export function isInlineImage(source: string): boolean {
  return INLINE_IMAGE.test(source);
}

export function inlineImageSize(source: string): PixelSize | null {
  if (!isInlineImage(source)) return null;
  const separator = source.indexOf(",");
  if (!source.slice(0, separator).toLowerCase().endsWith(";base64")) return null;
  return imageSizeFromBase64(source.slice(separator + 1));
}
