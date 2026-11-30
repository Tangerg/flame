import { type FileSaveResult, type SaveFileRequest } from "@flame/component-sdk";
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

// The PNG encoder needs an RGBA backing store of at most 64 MiB.
const MAX_EXPORT_PIXELS = 16_777_216;
const MAX_EXPORT_DIMENSION = 16_384;

function assertExportSize(width: number, height: number): void {
  if (
    !Number.isSafeInteger(width) || !Number.isSafeInteger(height) ||
    width <= 0 || height <= 0 ||
    width > MAX_EXPORT_DIMENSION || height > MAX_EXPORT_DIMENSION ||
    width * height > MAX_EXPORT_PIXELS
  ) {
    throw new RangeError("image dimensions exceed the PNG export budget");
  }
}

export type ImageExport = (source: string) => Promise<FileSaveResult>;

export function createImageExport(
  filenameStem: string,
  saveFile: (request: SaveFileRequest) => Promise<FileSaveResult>,
): ImageExport {
  return async (source) => {
    if (!isInlineImage(source)) throw new TypeError("image export requires an inline image");
    const size = inlineImageSize(source);
    if (size) assertExportSize(size.width, size.height);
    // Image decoding keeps SVG scripts and external resources inert. Only the
    // rasterized PNG crosses the file boundary, never executable source material.
    const image = new Image();
    image.src = source;
    await image.decode();
    assertExportSize(image.naturalWidth, image.naturalHeight);
    const canvas = document.createElement("canvas");
    canvas.width = image.naturalWidth;
    canvas.height = image.naturalHeight;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("image export could not create a canvas");
    context.drawImage(image, 0, 0);
    const blob = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((material) => {
        if (material) resolve(material);
        else reject(new Error("image export could not encode PNG material"));
      }, "image/png");
    });
    return saveFile({
      filename: `${filenameStem}.png`,
      mime: "image/png",
      bytes: new Uint8Array(await blob.arrayBuffer()),
    });
  };
}
