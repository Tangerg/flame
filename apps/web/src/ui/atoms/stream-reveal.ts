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
/** Nothing more is expected for the last word once no text has come for so long. */
const REST_MS = 500;
/** Duration shared by the reveal animation and the retention of its arrival offsets. */
export const FADE_MS = 210;

/** A place where a text may end while it comes, and the letters a reader sees on the way there. */
export interface Stop {
  end: number;
  letters: number;
}

/** Whether more of a text comes, has not come for a while, or has all come. */
export type TextState = "coming" | "resting" | "complete";

/**
 * Names the stops of a text behind FROM. It ends before what may still turn into something else,
 * so that nothing a reader has seen is taken back.
 */
export type StopReader = (source: string, from: number, state: TextState) => Generator<Stop, void>;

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

/** As much of a text as its stops let stand, behind FROM. */
function lastStop(stops: Iterable<Stop>, from: number): number {
  let last = from;
  for (const { end } of stops) {
    last = end;
  }
  return last;
}

/** Lets a text come into view at an even pace. */
export class StreamPacer {
  view: RevealedText;
  private rate = CHARACTERS_PER_SECOND;
  private credit = 0;
  private finishBy = 0;
  private stops?: Generator<Stop, void>;
  private next?: Stop | void;
  private text: string | LiveText;
  private source: string;

  /** Begins with what has come of the text as far as READS lets it stand, or with nothing. */
  constructor(text: string | LiveText, reads?: StopReader) {
    this.text = text;
    this.source = currentText(text);
    const end = this.live && reads ? lastStop(reads(this.source, 0, "coming"), 0) : undefined;
    this.view = plain(reads ? this.source.slice(0, end) : "");
  }

  private get live() {
    return typeof this.text !== "string";
  }

  /** Whether more of the text has come than it was told of, as when nobody showed it. */
  get isBehind() {
    return currentText(this.text) !== this.source;
  }

  /** Whether there is something to do in the next frame. A word that is not whole needs none. */
  get isMoving() {
    return !!this.next || this.view.arrivals.length > 0;
  }

  receive(
    text: string | LiveText,
    reads: StopReader,
    now: number,
    isPaced = true,
    state: TextState = typeof text === "string" ? "complete" : "coming",
  ) {
    const source = currentText(text);
    const goesOn = (this.live || this.finishBy > 0) && source.startsWith(this.source);
    const shown = goesOn ? this.view.text.length : 0;
    const stops = reads(source, shown, state);
    if (goesOn && isPaced) {
      if (state !== "complete") {
        this.finishBy = 0;
      } else if (this.live) {
        this.finishBy = now + FINISH_MS;
      }
      this.stops = stops;
      this.next = stops.next().value;
    } else {
      const text = source.slice(0, state === "complete" ? undefined : lastStop(stops, shown));
      if (this.view.text !== text || this.view.arrivals.length) this.view = plain(text);
      this.credit = 0;
      this.rate = CHARACTERS_PER_SECOND;
      this.finishBy = 0;
      this.next = undefined;
    }
    this.text = text;
    this.source = source;
  }

  /** Shows what the time since the last frame has paid for. */
  advance(now: number, deltaMs: number, duration: number) {
    const { text, arrivals } = this.view;
    const backlog = this.source.length - text.length;
    const dt = deltaMs / 1000;
    const target = Math.max(0.4 * CHARACTERS_PER_SECOND, backlog / BUFFER_SECONDS);
    this.rate += (target - this.rate) * Math.min(1, dt * RATE_RESPONSE);
    this.credit += this.rate * dt;
    if (this.finishBy) {
      const left = this.finishBy - now;
      this.credit = Math.max(this.credit, left <= 0 ? backlog : (backlog * deltaMs) / left);
    }
    let end = text.length;
    // A word comes with its first letter. The others are paid for before the next one.
    while (this.next && this.credit > 0) {
      ({ end } = this.next);
      this.credit -= this.next.letters;
      this.next = this.stops?.next().value;
    }
    if (!this.next) this.credit = 0;
    if (end > text.length) {
      this.view = {
        text: this.source.slice(0, end),
        arrivals: [
          ...arrivals.filter((run) => now - run.at < duration),
          { start: text.length, at: now },
        ],
      };
    } else if (arrivals.length && now - arrivals.at(-1)!.at >= duration) {
      this.view = plain(text);
    }
    if (!this.live && end === this.source.length) this.finishBy = 0;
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
function stepOf(pacer: StreamPacer, duration: number, show: (view: RevealedText) => void) {
  function step({ timestamp, delta }: { timestamp: number; delta: number }) {
    const previous = pacer.view;
    pacer.advance(timestamp, delta, duration);
    // Commit this frame before the list measures it. A deferred commit can
    // add another line inside ResizeObserver and leave the tail a frame behind.
    if (previous !== pacer.view) flushSync(() => show(pacer.view));
    if (pacer.isMoving) frame.update(step);
  }
  return step;
}

type Activity = "active" | "inactive" | "hidden";
const windowActivity = (): Activity =>
  document.hidden ? "hidden" : document.hasFocus() ? "active" : "inactive";
const resting = (): Activity => "inactive";
const idle = () => () => {};

/** Paces a text that is being written, by the stops that READS names. */
export function useStreamReveal(
  text: string | LiveText,
  reads: StopReader,
  pacer: StreamPacer,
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

  const tick = useMemo(() => stepOf(pacer, FADE_MS * scale, setView), [pacer, scale]);

  useLayoutEffect(() => () => cancelFrame(tick), [tick, animate]);
  useLayoutEffect(() => {
    if (waits) return;
    let rest: number | undefined;
    function receive(isPaced: boolean, state?: TextState) {
      const shown = pacer.view;
      pacer.receive(text, reads, performance.now(), isPaced, state);
      if (pacer.view !== shown) setView(pacer.view);
      if (pacer.isMoving) frame.update(tick);
      clearTimeout(rest);
      if (live && !state) rest = window.setTimeout(receive, REST_MS, animate, "resting");
    }
    // The pacer of a row that moved has gone on since this one was drawn.
    setView(pacer.view);
    receive(animate && !pacer.isBehind);
    const stop = typeof text === "string" ? undefined : text.subscribe(() => receive(animate));
    return () => {
      stop?.();
      clearTimeout(rest);
    };
  }, [pacer, text, live, reads, waits, animate, tick]);

  return view;
}
