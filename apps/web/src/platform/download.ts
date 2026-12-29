export function downloadBlob(filename: string, blob: Blob): void {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  let dispatched = false;
  try {
    document.body.append(anchor);
    anchor.click();
    dispatched = true;
  } finally {
    anchor.remove();
    // The browser reports dispatch, not download completion. Keep the URL
    // briefly available for navigation, but never retain it on failed dispatch.
    if (dispatched) {
      setTimeout(() => URL.revokeObjectURL(url), 1_000);
    } else {
      URL.revokeObjectURL(url);
    }
  }
}
