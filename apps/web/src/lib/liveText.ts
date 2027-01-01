/** Text that is still being written. It only gets longer. */
export interface LiveText {
  read(): string;
  subscribe(changed: () => void): () => void;
}

/** What it says now. */
export function currentText(text: string | LiveText): string {
  return typeof text === "string" ? text : text.read();
}
