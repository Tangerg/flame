import { useContentVisible } from "@flame/ui";
import { cancelFrame, frame } from "motion";
import { useLayoutEffect, useMemo, useState, useSyncExternalStore } from "react";
import { flushSync } from "react-dom";
import { useMotionScale } from "@/lib/appearance";
import { currentText, type LiveText } from "@/lib/liveText";

const CHARACTERS_PER_SECOND = 110;
const BUFFER_SECONDS = 0.4;
const RATE_RESPONSE = 5;
const FINISH_MS = 260;
/** Duration shared by the reveal animation and the retention of its arrival offsets. */
export const FADE_MS = 210;
const graphemes = new Intl.Segmenter(undefined, { granularity: "grapheme" });

const CJK = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u;
const CLOSING = /^[\p{Pe}\p{Pf}、。，．！？：；…,.!?:;％%]/u;
const WORD = /^[\p{L}\p{N}\p{M}_'’]/u;

/** Controls whether adjacent letters arrive individually or as a word. */
export type StreamUnit = "letter" | "word";
type UnitChoice = StreamUnit | ((candidate: string) => StreamUnit);
/** UTF-16 start offset and reveal time on the local animation clock. */
export interface Arrival {
  start: number;
  at: number;
}

/** The visible source prefix and its recent arrivals. */
export interface RevealedText {
  text: string;
  arrivals: readonly Arrival[];
}

const noArrivals: readonly Arrival[] = [];
function plain(text: string): RevealedText {
  return { text, arrivals: noArrivals };
}

/** Keep source offsets in UTF-16 for Markdown, but charge the clock per grapheme. */
export class StreamPacer {
  view: RevealedText;
  private rate = CHARACTERS_PER_SECOND;
  private credit = 0;
  private finishBy = 0;
  private ends: number[] = [];
  private consumed = 0;
  private text: string | LiveText;
  private source: string;

  /** Begins with SHOWN of the text in view. */
  constructor(text: string | LiveText, shown = currentText(text)) {
    this.view = plain(shown);
    this.text = text;
    this.source = currentText(text);
  }

  private get live() {
    return typeof this.text !== "string";
  }

  /** Whether more of the text has come than it was told of, as when nobody showed it. */
  get isBehind() {
    return currentText(this.text) !== this.source;
  }

  receive(text: string | LiveText, now: number, animate = true, through = 0) {
    const source = currentText(text);
    const live = typeof text !== "string";
    const append = animate && (this.live || this.finishBy > 0) && source.startsWith(this.source);
    if (!append) {
      if (this.view.text !== source || this.view.arrivals.length) this.view = plain(source);
      this.credit = 0;
      this.rate = CHARACTERS_PER_SECOND;
      this.finishBy = 0;
    } else if (live) {
      this.finishBy = 0;
    } else if (this.live) {
      this.finishBy = now + FINISH_MS;
    }
    this.text = text;
    this.source = source;
    this.ends = [];
    this.consumed = 0;
    if (this.view.text.length < through) this.view = plain(source.slice(0, through));
    const start = this.view.text.length;
    if (start === source.length) return;
    for (const { index, segment } of graphemes.segment(source.slice(start))) {
      this.ends.push(start + index + segment.length);
    }
  }

  private boundary(end: number): boolean {
    const previous = String.fromCodePoint(
      this.source.codePointAt(this.ends[end - 2] ?? this.view.text.length)!,
    );
    if (/\s/u.test(previous)) return true;
    const next = this.source.codePointAt(this.ends[end - 1]!);
    // The next chunk may continue a word or supply punctuation for this CJK character.
    if (next === undefined) return !this.live || !WORD.test(previous);
    const following = String.fromCodePoint(next);
    if (CLOSING.test(following)) return false;
    return (
      CJK.test(previous) || CJK.test(following) || !WORD.test(previous) || !WORD.test(following)
    );
  }

  advance(now: number, deltaMs: number, unit: UnitChoice, duration: number): boolean {
    const backlog = this.ends.length - this.consumed;
    const dt = deltaMs / 1000;
    const target = Math.max(0.4 * CHARACTERS_PER_SECOND, backlog / BUFFER_SECONDS);
    this.rate += (target - this.rate) * Math.min(1, dt * RATE_RESPONSE);
    this.credit = Math.min(backlog, this.credit + this.rate * dt);
    if (this.finishBy) {
      const left = this.finishBy - now;
      this.credit = Math.max(this.credit, left <= 0 ? backlog : (backlog * deltaMs) / left);
    }
    const limit = this.consumed + Math.min(backlog, Math.floor(this.credit));
    let next = limit;
    if (next > this.consumed) {
      const step =
        typeof unit === "function" ? unit(this.source.slice(0, this.ends[next - 1])) : unit;
      if (step === "word") {
        while (next > this.consumed && !this.boundary(next)) {
          next--;
        }
      }
    }
    if (next > this.consumed) {
      const { text, arrivals } = this.view;
      this.view = {
        text: this.source.slice(0, this.ends[next - 1]),
        arrivals: [
          ...arrivals.filter((run) => now - run.at < duration),
          { start: text.length, at: now },
        ],
      };
      this.credit -= next - this.consumed;
      this.consumed = next;
    }
    const queued = limit < this.ends.length;
    if (this.consumed === this.ends.length) {
      this.ends.length = 0;
      this.consumed = 0;
      this.credit = 0;
    }
    const last = this.view.arrivals.at(-1);
    if (last && now - last.at >= duration) this.view = plain(this.view.text);
    if (!this.live && this.view.text === this.source) this.finishBy = 0;
    // A partial word needs more input, not an idle animation loop.
    return queued || this.view.arrivals.length > 0;
  }
}

function watchActivity(changed: () => void) {
  window.addEventListener("focus", changed);
  window.addEventListener("blur", changed);
  document.addEventListener("visibilitychange", changed);
  return () => {
    window.removeEventListener("focus", changed);
    window.removeEventListener("blur", changed);
    document.removeEventListener("visibilitychange", changed);
  };
}

/** Shows the words of one frame, and asks for the next while more of them wait. */
function stepOf(
  pacer: StreamPacer,
  unit: UnitChoice,
  duration: number,
  show: (view: RevealedText) => void,
) {
  function step({ timestamp, delta }: { timestamp: number; delta: number }) {
    const previous = pacer.view;
    const pending = pacer.advance(timestamp, delta, unit, duration);
    // Commit this frame before the list measures it. A deferred commit can
    // add another line inside ResizeObserver and leave the tail a frame behind.
    if (previous !== pacer.view) flushSync(() => show(pacer.view));
    if (pending) frame.update(step);
  }
  return step;
}

type Activity = "active" | "inactive" | "hidden";
const windowActivity = (): Activity =>
  document.hidden ? "hidden" : document.hasFocus() ? "active" : "inactive";
const resting = (): Activity => "inactive";
const idle = () => () => {};
const nowhere = () => 0;

/** Paces prose while keeping the source through a mounted renderer immediately available. */
export function useStreamReveal(
  text: string | LiveText,
  unit: UnitChoice,
  pacer: StreamPacer,
  /** How far a text goes that a renderer needs whole. */
  through: (source: string) => number = nowhere,
): RevealedText {
  const visible = useContentVisible();
  const scale = useMotionScale();
  const [view, setView] = useState(pacer.view);
  const live = typeof text !== "string";
  const arriving = live || view.text !== text || view.arrivals.length > 0;
  const activity = useSyncExternalStore(
    arriving ? watchActivity : idle,
    arriving ? windowActivity : resting,
  );
  // WebKit can suspend animation frames while the transport keeps delivering text.
  const animate = visible && scale > 0 && activity === "active";
  // What nobody sees come is shown once somebody does.
  const waits = live && (!visible || activity === "hidden");

  const tick = useMemo(() => stepOf(pacer, unit, FADE_MS * scale, setView), [pacer, unit, scale]);

  useLayoutEffect(() => () => cancelFrame(tick), [tick, animate]);
  useLayoutEffect(() => {
    if (waits) return;
    function receive(paced: boolean) {
      const source = currentText(text);
      const shown = pacer.view;
      pacer.receive(text, performance.now(), paced, through(source));
      if (pacer.view !== shown) setView(pacer.view);
      if (pacer.view.text !== source || pacer.view.arrivals.length) frame.update(tick);
    }
    // The pacer of a row that moved has gone on since this one was drawn.
    setView(pacer.view);
    receive(animate && !pacer.isBehind);
    if (typeof text !== "string") return text.subscribe(() => receive(animate));
  }, [pacer, text, waits, animate, tick, through]);

  // A renderer already has the new fence body. Expose the corresponding
  // Markdown in this commit instead of parsing the previous prefix first.
  if (typeof text === "string" && view.text !== text) {
    const needed = through(text);
    if (view.text.length < needed) return plain(text.slice(0, needed));
  }
  return view;
}
