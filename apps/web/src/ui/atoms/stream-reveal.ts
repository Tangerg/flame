import { useContentVisible } from "@flame/ui";
import { cancelFrame, frame } from "motion";
import { useLayoutEffect, useMemo, useState, useSyncExternalStore } from "react";
import { flushSync } from "react-dom";
import { useMotionScale } from "@/lib/appearance";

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
  private source: string;
  private live: boolean;

  constructor(text: string, live: boolean) {
    this.view = plain(text);
    this.source = text;
    this.live = live;
  }

  get receivedText() {
    return this.source;
  }

  receive(text: string, live: boolean, now: number, animate = true, through = 0) {
    const append = animate && (this.live || this.finishBy > 0) && text.startsWith(this.source);
    if (!append) {
      if (this.view.text !== text || this.view.arrivals.length) this.view = plain(text);
      this.credit = 0;
      this.rate = CHARACTERS_PER_SECOND;
      this.finishBy = 0;
    } else if (live) {
      this.finishBy = 0;
    } else if (this.live) {
      this.finishBy = now + FINISH_MS;
    }
    this.live = live;
    this.source = text;
    this.ends = [];
    this.consumed = 0;
    if (this.view.text.length < through) this.view = plain(text.slice(0, through));
    const start = this.view.text.length;
    if (start === text.length) return;
    for (const { index, segment } of graphemes.segment(text.slice(start))) {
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

const inactive = () => false;
const active = () => !document.hidden && document.hasFocus();
const idle = () => () => {};

/** Paces prose while keeping the source through a mounted renderer immediately available. */
export function useStreamReveal(
  text: string,
  live: boolean,
  unit: UnitChoice,
  pacer: StreamPacer,
  through = 0,
) {
  const visible = useContentVisible();
  const scale = useMotionScale();
  const [view, setView] = useState(pacer.view);
  // WebKit can suspend animation frames while the transport keeps delivering text.
  const pacing = visible && scale > 0 && (live || view.text !== text || view.arrivals.length > 0);
  const animate = useSyncExternalStore(pacing ? watchActivity : idle, pacing ? active : inactive);

  const tick = useMemo(() => stepOf(pacer, unit, FADE_MS * scale, setView), [pacer, unit, scale]);

  useLayoutEffect(() => () => cancelFrame(tick), [tick, animate]);
  useLayoutEffect(() => {
    pacer.receive(text, live, performance.now(), animate, through);
    setView(pacer.view);
    if (pacer.view.text !== text || pacer.view.arrivals.length) frame.update(tick);
  }, [pacer, text, live, animate, tick, through]);

  // A renderer already has the new fence body. Expose the corresponding
  // Markdown in this commit instead of parsing the previous prefix first.
  return view.text.length < through ? plain(text.slice(0, through)) : view;
}
