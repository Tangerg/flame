import * as stylex from "@stylexjs/stylex";
import { Fragment, useLayoutEffect, useRef } from "react";
import { color, radius, surface } from "../tokens.stylex";
import { observeTextAppearance } from "./text-clipping";

const styles = stylex.create({
  match: {
    color: color.foreground,
    backgroundColor: surface.match,
    borderRadius: radius.mark,
  },
});
const characters = new Intl.Segmenter();
const words = new Intl.Segmenter(undefined, { granularity: "word" });

/** Literal search across line breaks, tabs and repeated spaces. */
export function literalPhrase(query: string) {
  const terms = query.match(/\S+/gu);
  if (!terms) return;
  const parts = terms.map((word) =>
    word.replace(/[\\^$.*+?()[\]{}|]/g, "\\$&"),
  );
  return new RegExp(parts.join("\\s+"), "iu");
}

function Lead({ text, start }: { text: string; start: number }) {
  const prefix = useRef<HTMLSpanElement>(null);
  const ellipsis = useRef<HTMLSpanElement>(null);
  const segments = characters.segment(text);
  let from = start;
  for (let count = 0; count < 10 && from > 0; count++) {
    from = segments.containing(from - 1)!.index;
  }
  const word = words.segment(text).containing(from);
  if (word && word.index < from && word.index + word.segment.length < start) {
    from = word.index + word.segment.length;
  }
  useLayoutEffect(() => {
    const lead = prefix.current;
    const dots = ellipsis.current;
    const box = lead?.parentElement;
    const hit = box?.querySelector("mark");
    if (!lead || !dots || !box || !hit) return;
    const fit = () => {
      lead.classList.remove("sr-only");
      dots.hidden = true;
      if (
        hit.getBoundingClientRect().bottom >
        box.getBoundingClientRect().bottom + 1
      ) {
        lead.classList.add("sr-only");
        dots.hidden = false;
      }
    };
    const resize = new ResizeObserver(fit);
    resize.observe(box);
    const stop = observeTextAppearance(box.ownerDocument, fit);
    fit();
    return () => {
      resize.disconnect();
      stop();
    };
  }, [text, start, from]);
  return from === 0 ? (
    text.slice(0, start)
  ) : (
    <>
      <span ref={prefix} className="sr-only">
        {text.slice(0, from)}
      </span>
      <span ref={ellipsis} aria-hidden>
        …
      </span>
      {text.slice(from, start)}
    </>
  );
}

/** Keep the first hit in view even when the start of the excerpt is too long. */
export function MarkedPhrase({
  text,
  phrase,
  excerpt,
}: {
  text: string;
  phrase?: RegExp;
  excerpt?: boolean;
}) {
  const found = phrase?.exec(text);
  if (!found) return text;
  const segments = characters.segment(text);
  const start = segments.containing(found.index)!.index;
  const last = segments.containing(found.index + found[0].length - 1)!;
  const end = last.index + last.segment.length;
  return (
    <>
      {excerpt && start > 0 ? (
        <Lead text={text} start={start} />
      ) : (
        text.slice(0, start)
      )}
      <mark {...stylex.props(styles.match)}>{text.slice(start, end)}</mark>
      {text.slice(end)}
    </>
  );
}

/** A part of a text in UTF-16 units. */
export interface TextSpan {
  readonly start: number;
  readonly end: number;
}

/** Marks parts that are already known, in the order of the text. */
export function MarkedSpans({
  text,
  spans,
}: {
  text: string;
  spans: readonly TextSpan[];
}) {
  return (
    <>
      {spans.map(({ start, end }, index) => (
        <Fragment key={start}>
          {text.slice(spans[index - 1]?.end, start)}
          <mark {...stylex.props(styles.match)}>{text.slice(start, end)}</mark>
        </Fragment>
      ))}
      {text.slice(spans.at(-1)?.end)}
    </>
  );
}
