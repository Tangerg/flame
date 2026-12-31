import {
  createContext,
  createElement,
  useCallback,
  useContext,
  type ReactNode,
} from "react";
export interface CopyReceipt {
  readonly id: string;
  readonly label: string;
  readonly status: "copied" | "failed";
}
const Receipt = createContext<((receipt: CopyReceipt) => void) | null>(null);
export function ClipboardReceiptProvider({
  onReceipt,
  children,
}: {
  onReceipt(receipt: CopyReceipt): void;
  children: ReactNode;
}) {
  return createElement(Receipt, { value: onReceipt }, children);
}
/** Code as a block of its own, for places that take rich text. */
export function clipboardCode(text: string): HTMLPreElement {
  const block = document.createElement("pre");
  block.dir = "ltr";
  block.appendChild(document.createElement("code")).textContent = text;
  return block;
}
export async function copyText(text: string): Promise<boolean> {
  if (!text || !navigator.clipboard) return false;
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}
export function useCopy(
  material: string | (() => string),
  label: string,
  write: (material: string) => Promise<boolean> = copyText,
  feedback: "receipt" | "inline" = "receipt",
): () => Promise<boolean> {
  const publish = useContext(Receipt);
  return useCallback(async () => {
    const id = crypto.randomUUID();
    const accepted = await write(
      typeof material === "function" ? material() : material,
    );
    if (!accepted || feedback === "receipt") {
      publish?.(
        Object.freeze({ id, label, status: accepted ? "copied" : "failed" }),
      );
    }
    return accepted;
  }, [material, label, write, publish, feedback]);
}
