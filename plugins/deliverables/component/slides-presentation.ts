import type { Translate } from "@flame/component-sdk";
import type { CanvasItem } from "@flame/ui";
import type { ChartData, Frame } from "../contracts/content";
import type { ElementView, SlideLayout, SlideView } from "../contracts/layouts";

export const EMU_PER_INCH = 914400;

export function inches(value: number): string {
  return String(Math.round((value / EMU_PER_INCH) * 1000) / 1000);
}

export const frameText = (frame: Frame) =>
  `${inches(frame.x)}, ${inches(frame.y)} · ${inches(frame.width)} × ${inches(frame.height)} in`;

export const chartText = (data: ChartData) =>
  data.series
    .map(
      (series) =>
        `${series.name}: ${data.categories
          .map(
            (category, point) => `${category} ${series.values[point] ?? "–"}`,
          )
          .join(" · ")}`,
    )
    .join("; ");

// Runs carry no paragraph boundaries, so joining them would fuse words.
function excerpt(element: ElementView): string {
  const runs = element.text.filter((run) => run.text.trim());
  const text = (runs[0]?.text ?? "").replace(/\s+/gu, " ").trim();
  return text.length > 80 || runs.length > 1 ? `${text.slice(0, 80)}…` : text;
}

export function label(element: ElementView, t: Translate): string {
  return excerpt(element) || element.name || t(`slides.kind.${element.kind}`);
}

const fills: Partial<Record<ElementView["kind"], CanvasItem["fill"]>> = {
  chart: "accent",
  table: "accent",
  picture: "muted",
  text: "plain",
};

export function canvasItem(element: ElementView, t: Translate): CanvasItem {
  return {
    key: element.id,
    label: label(element, t),
    accessibleName: elementName(element, t),
    frame: element.frame,
    rotation: element.rotation,
    fill: fills[element.kind],
  };
}

export function elementName(element: ElementView, t: Translate) {
  const kind = t(`slides.kind.${element.kind}`);
  const title = label(element, t);
  return title === kind ? kind : `${kind} · ${title}`;
}

export function slideChoice(slide: SlideView, t: Translate) {
  const first = slide.elements.find((entry) => entry.kind === "text");
  const title = slide.name || (first && excerpt(first));
  return {
    value: slide.id,
    label: [
      t("slides.slide", { number: slide.number }),
      slide.hidden && t("slides.hidden"),
      title,
    ]
      .filter(Boolean)
      .join(" · "),
    keywords: [String(slide.number)],
  };
}

export function elementChoice(
  element: ElementView,
  changed: boolean,
  t: Translate,
) {
  const title = elementName(element, t);
  const detail = !element.frame && t("slides.noFrame");
  return {
    value: element.id,
    label: [changed && t("slides.changed"), title, detail]
      .filter(Boolean)
      .join(" · "),
    description:
      element.name && !title.includes(element.name) ? element.name : undefined,
    keywords: [element.name],
  };
}

export type SlideTarget = { slide: string; element?: string };

/** An element identity names its slide part before "#element:". */
export function slideTarget(object: string): SlideTarget {
  const separator = object.indexOf("#element:");
  return separator < 0
    ? { slide: object }
    : { slide: object.slice(0, separator), element: object };
}

export function slideName(
  slide: SlideView,
  t: Translate,
  element?: ElementView,
) {
  const name = t("slides.slide", { number: slide.number });
  const value = element && label(element, t);
  return [name, slide.name, value !== slide.name && value]
    .filter(Boolean)
    .join(" · ");
}

/**
 * A comment on the selection quotes the element's text, or the slide's name.
 */
export function slideComment(
  slide: SlideView,
  elementId: string | undefined,
  t: Translate,
) {
  const element = slide.elements.find((entry) => entry.id === elementId);
  return element
    ? {
        object: element.id,
        quote: element.text.map((run) => run.text).join(""),
        label: slideName(slide, t, element),
      }
    : { object: slide.id, quote: slide.name, label: slideName(slide, t) };
}

/**
 * Slide and element identities survive revisions, so an anchored object is
 * named wherever the shown revision still has it.
 */
export function describeSlideObject(
  layout: SlideLayout,
  object: string,
  t: Translate,
): string | undefined {
  const target = slideTarget(object);
  const slide = layout.slides.find((entry) => entry.id === target.slide);
  if (!slide || !target.element) return slide && slideName(slide, t);
  const element = slide.elements.find((entry) => entry.id === target.element);
  return element && slideName(slide, t, element);
}
