import { presentedReaderLines } from "../reader-selection";

const ACTION =
  '[data-slot="button"]:not([aria-expanded]), [data-slot="message-toggle"]';

/** What an element within a text is, if it is no part of the text. */
export function readingTextPresentation(
  element: Element,
): "assistive" | "action" | undefined {
  if (
    element.classList.contains("sr-only") ||
    element.hasAttribute("data-reading-preview")
  ) {
    return "assistive";
  }
  if (element.matches(ACTION)) {
    return "action";
  }
}

const codeContent = Symbol();
const codeContentChanged = "flame-code-content-changed";
type CodeHost = Element & { [codeContent]?: Element };

function codeHighlightStyles(
  scope: HTMLElement,
  rules: Readonly<Record<string, string>>,
) {
  let styled = new Set<ShadowRoot>();
  let sheet: CSSStyleSheet | undefined;
  return (ranges: readonly Range[]) => {
    const next = new Set<ShadowRoot>();
    for (const range of ranges) {
      const text = range.commonAncestorContainer;
      const root = text.getRootNode();
      if (!(root instanceof ShadowRoot) || !scope.contains(root.host)) continue;
      if ((root.host as CodeHost)[codeContent]?.contains(text)) next.add(root);
    }
    if (!sheet) {
      if (!next.size) return;
      sheet = new CSSStyleSheet();
      for (const [name, declarations] of Object.entries(rules)) {
        const index = sheet.insertRule(`::highlight(${CSS.escape(name)}) {}`);
        (sheet.cssRules[index] as CSSStyleRule).style.cssText = declarations;
      }
    }
    for (const root of styled) {
      if (!next.has(root)) {
        root.adoptedStyleSheets = root.adoptedStyleSheets.filter(
          (style) => style !== sheet,
        );
      }
    }
    for (const root of next) {
      if (!root.adoptedStyleSheets.includes(sheet)) {
        root.adoptedStyleSheets.push(sheet);
      }
    }
    styled = next;
  };
}

export function presentCodeContent(
  host: Element,
  content: Element | null,
): void {
  const reader = host as CodeHost;
  if (content) {
    reader[codeContent] = content;
  } else {
    delete reader[codeContent];
  }
  // A renderer can replace token nodes inside the same content element.
  host.dispatchEvent(new Event(codeContentChanged, { bubbles: true }));
}

export function presentedCodeIn(scope: HTMLElement) {
  return {
    styleHighlights: (rules: Readonly<Record<string, string>>) =>
      codeHighlightStyles(scope, rules),
    linesAt(element: Element): readonly Element[] | undefined {
      const content = (element as CodeHost)[codeContent];
      if (content && scope.contains(element)) {
        return presentedReaderLines(content);
      }
    },
    subscribe(changed: () => void): () => void {
      const controller = new AbortController();
      let queued = false;
      const notify = () => {
        if (queued) return;
        queued = true;
        queueMicrotask(() => {
          queued = false;
          if (!controller.signal.aborted) changed();
        });
      };
      scope.addEventListener(codeContentChanged, notify, {
        signal: controller.signal,
      });
      return () => controller.abort();
    },
  };
}
