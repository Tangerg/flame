import { useEffect, useLayoutEffect, useState, type ReactNode } from "react";
import { i18n } from "@pierre/diffs";
import { WorkerPoolContextProvider } from "@pierre/diffs/react";
import workerSource from "@pierre/diffs/worker/worker-portable.js?raw";
import { CodeHighlightProvider } from "@flame/ui";
import { localeToBcp47, useLocale, useT } from "@/lib/i18n";
import { CODE_RENDERING } from "./pierreAppearance";
import { PierreDiff } from "./PierreDiff";
import { PierreReview } from "./PierreReview";
import { SyntaxWorker } from "./syntax";

const poolOptions = {
  // Blob workers inherit the page CSP, which grants worker-src blob: but no Wasm.
  workerFactory() {
    const url = URL.createObjectURL(new Blob([workerSource], { type: "text/javascript" }));
    try {
      return new Worker(url, { type: "module" });
    } finally {
      URL.revokeObjectURL(url);
    }
  },
};

export function CodeHighlighting({ children }: { children: ReactNode }) {
  const locale = useLocale();
  const t = useT();
  const [syntax] = useState(() => new SyntaxWorker());
  useEffect(() => () => syntax.close(), [syntax]);
  // Pierre keeps one module-wide catalog for every reader it renders.
  useLayoutEffect(() => {
    i18n.set({
      locale: localeToBcp47(locale),
      messages: {
        unmodifiedLines: t("diff.unmodifiedLines"),
        unknownUnmodifiedLines: t("diff.unknownUnmodifiedLines"),
        expandAll: t("diff.expandAll"),
        noNewlineAtEndOfFile: t("diff.noNewline"),
      },
    });
  }, [locale, t]);
  return (
    <WorkerPoolContextProvider poolOptions={poolOptions} highlighterOptions={CODE_RENDERING}>
      <CodeHighlightProvider openSyntax={syntax.open} diff={PierreDiff} review={PierreReview}>
        {children}
      </CodeHighlightProvider>
    </WorkerPoolContextProvider>
  );
}
