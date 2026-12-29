/** Cancellation and an empty selection resolve null; a failed read of a selected file rejects. */
export function pickTextFile(accept: string, signal: AbortSignal): Promise<string | null> {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    const input = document.createElement("input");
    let pending = true;
    const settle = (publish: () => void) => {
      if (!pending) return;
      pending = false;
      input.onchange = null;
      input.removeEventListener("cancel", cancel);
      signal.removeEventListener("abort", abort);
      publish();
    };
    const cancel = () => settle(() => resolve(null));
    const abort = () => settle(() => reject(signal.reason));
    signal.addEventListener("abort", abort, { once: true });
    input.type = "file";
    input.accept = accept;
    input.addEventListener("cancel", cancel, { once: true });
    input.onchange = () => {
      const file = input.files?.[0];
      if (!file) return cancel();
      void file.text().then(
        (text) => settle(() => resolve(text)),
        (error: unknown) => settle(() => reject(error)),
      );
    };
    input.click();
  });
}
