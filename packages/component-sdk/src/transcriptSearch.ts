import type { TranscriptSearchInput } from "./index";

export function transcriptTextPresentation(
  reader: TranscriptSearchInput,
  element: Element,
) {
  if (reader.presentationOf) return reader.presentationOf(element);
  // Retire these published markers when Hosts predating presentationOf in profile 17 leave support.
  if (element.classList.contains("sr-only")) return "assistive";
  if (element.matches('[data-slot="button"]:not([aria-expanded])'))
    return "action";
}
