import {
  excerptHTML,
  excerptText,
  isOfCode,
  isOfMarkdown,
  selectedExcerpt,
} from "@/ui/atoms/excerpt";

/** Copies what is selected of an answer as it reads, for plain and for rich text. */
export function installMarkdownCopy(document: Document): () => void {
  const onCopy = (event: ClipboardEvent) => {
    if (event.defaultPrevented || !event.clipboardData) return;
    const selection = document.getSelection();
    const excerpt = selection && selectedExcerpt(selection);
    if (!excerpt || !isOfMarkdown(excerpt) || isOfCode(excerpt)) return;
    event.clipboardData.setData("text/html", excerptHTML(excerpt));
    event.clipboardData.setData("text/plain", excerptText(excerpt));
    event.preventDefault();
  };
  document.addEventListener("copy", onCopy, true);
  return () => document.removeEventListener("copy", onCopy, true);
}
