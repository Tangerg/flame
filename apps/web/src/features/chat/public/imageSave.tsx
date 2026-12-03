import { createContext, useContext, type ReactNode } from "react";
import { type FileSaveResult } from "@flame/component-sdk";

// The host saves an inline image as a PNG file; the chat feature only asks for it.
export type ImageExport = (source: string) => Promise<FileSaveResult>;

const ImageSaveContext = createContext<ImageExport | null>(null);
export function ImageSaveProvider({
  saveImage,
  children,
}: {
  saveImage: ImageExport;
  children: ReactNode;
}) {
  return <ImageSaveContext value={saveImage}>{children}</ImageSaveContext>;
}
export function useImageSave(): ImageExport {
  const save = useContext(ImageSaveContext);
  if (!save) throw new Error("ImageSaveProvider is missing");
  return save;
}
