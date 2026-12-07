import type { InputImage } from "@/features/composer/domain/draft";

export async function fileToInputImage(
  file: File,
  signal?: AbortSignal,
): Promise<InputImage> {
  const dataUrl = await new Promise<string>((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason);
      return;
    }
    const reader = new FileReader();
    const abort = () => reader.abort();
    const cleanup = () => {
      signal?.removeEventListener("abort", abort);
      reader.onload = reader.onerror = reader.onabort = null;
    };
    reader.onload = () => {
      cleanup();
      resolve(reader.result as string);
    };
    reader.onerror = () => {
      const error = reader.error;
      cleanup();
      reject(error ?? new Error("file read failed"));
    };
    reader.onabort = () => {
      cleanup();
      reject(new DOMException("file read aborted", "AbortError"));
    };
    signal?.addEventListener("abort", abort, { once: true });
    try {
      reader.readAsDataURL(file);
    } catch (cause) {
      cleanup();
      reject(cause);
    }
  });
  const comma = dataUrl.indexOf(",");
  const data = comma >= 0 ? dataUrl.slice(comma + 1) : dataUrl;
  return { mime: file.type, data };
}

export function isImageFile(file: File): boolean {
  return file.type.startsWith("image/");
}

export function imageFiles(list: FileList | readonly File[] | null | undefined): File[] {
  return list ? Array.from(list).filter(isImageFile) : [];
}
