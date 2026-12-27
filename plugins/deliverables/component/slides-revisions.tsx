import { useMemo } from "react";
import { type Translate } from "@flame/component-sdk";
import { type ChartData, type Frame } from "../contracts/content";
import { type ElementView, type SlideLayout } from "../contracts/layouts";
import type { Draft } from "./live-draft";
import { Reconcile } from "./live";
import {
  proposedValue,
  reconcile,
  withCurrent,
  type SlideOperation,
} from "./slides-draft";
import { chartText, frameText, label } from "./slides-presentation";

export function describeSlideOperation(
  operation: SlideOperation,
  base: SlideLayout | undefined,
  t: Translate,
) {
  if (operation.type === "replaceText")
    return t("slides.op.replaceText", { text: operation.text.slice(0, 60) });
  const element = base?.slides
    .flatMap((slide) => slide.elements)
    .find((entry) => entry.id === operation.id);
  const name = element ? label(element, t) : operation.id;
  return t(`slides.op.${operation.type}`, { name });
}

function show(operation: SlideOperation, value: unknown, t: Translate) {
  if (operation.type === "setFrame") return frameText(value as Frame);
  if (operation.type === "setChartData") return chartText(value as ChartData);
  if (operation.type === "setChartLegend")
    return t(`slides.chart.legend.${value}`);
  if (operation.type === "deleteElement") return label(value as ElementView, t);
  return String(value);
}

export function slideSuggestion(
  operation: SlideOperation,
  base: SlideLayout,
  t: Translate,
) {
  const slide = base.slides.find(
    (entry) =>
      entry.elements.some(
        (element) =>
          element.id === operation.id ||
          element.text.some((run) => run.id === operation.id),
      ) || entry.notes.some((run) => run.id === operation.id),
  );
  const page = slide && t("slides.slide", { number: slide.number });
  if (operation.type === "replaceText") {
    const element = slide?.elements.find((el) =>
      el.text.some((run) => run.id === operation.id),
    );
    const location = element
      ? element.name || t(`slides.kind.${element.kind}`)
      : t("changes.notes");
    return {
      title: [page, location].filter(Boolean).join(" · "),
      original: operation.expect,
      revised: operation.text,
    };
  }
  const title = [page, describeSlideOperation(operation, base, t)]
    .filter(Boolean)
    .join(" · ");
  if (operation.type === "deleteElement") {
    const element = savedElement(base, operation.id);
    const original =
      element?.text.map((run) => run.text).join("\n") ||
      (element?.chart ? chartText(element.chart.data) : element?.name) ||
      "";
    return { title, original, revised: "" };
  }
  return {
    title,
    original: show(operation, operation.expect, t),
    revised: show(operation, proposedValue(operation), t),
  };
}

export function SlideReconcile({
  base,
  head,
  draft,
  onRebase,
  onDiscard,
  t,
}: {
  base: SlideLayout;
  head: { id: string; layout: SlideLayout };
  draft: Draft<SlideOperation>;
  onRebase(draft: Draft<SlideOperation>): void;
  onDiscard(): void;
  t: Translate;
}) {
  const results = useMemo(
    () => reconcile(base, head.layout, draft.operations),
    [base, head.layout, draft.operations],
  );
  return (
    <Reconcile
      results={results}
      head={head.id}
      describe={(operation) => describeSlideOperation(operation, base, t)}
      mine={(operation) =>
        operation.type === "deleteElement"
          ? t("slides.kind.deleted")
          : show(operation, proposedValue(operation), t)
      }
      theirs={(result) => show(result.operation, result.current, t)}
      withCurrent={withCurrent}
      onRebase={onRebase}
      onDiscard={onDiscard}
      t={t}
    />
  );
}

export function savedElement(
  layout: SlideLayout | undefined,
  id: string | undefined,
): ElementView | undefined {
  if (id === undefined) return undefined;
  return layout?.slides
    .flatMap((entry) => entry.elements)
    .find((entry) => entry.id === id);
}
