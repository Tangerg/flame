const MESSAGE = "data-transcript-message-id";
const OUTCOME = "data-run-outcome";
const STEPS = "data-steps-of";

function partsOf(mark: string, id: string) {
  return `[${mark}="${CSS.escape(id)}"]`;
}

/** Marks where a transcript shows a message. */
export function messageMarker(messageId: string) {
  return { [MESSAGE]: messageId };
}

export function messageIn(transcript: Element, messageId: string) {
  return transcript.querySelector<HTMLElement>(partsOf(MESSAGE, messageId));
}

/** Marks where a transcript says how a Run ended other than well. */
export function runOutcomeMarker(runId: string) {
  return { [OUTCOME]: runId };
}

export function runOutcomeIn(transcript: Element, runId: string) {
  return transcript.querySelector<HTMLElement>(partsOf(OUTCOME, runId));
}

/** Marks the steps of a Run, which a transcript can show in several places. */
export function runStepsMarker(runId: string | undefined) {
  return { [STEPS]: runId };
}

export function runStepsIn(transcript: Element, runId: string) {
  return [...transcript.querySelectorAll<HTMLElement>(partsOf(STEPS, runId))];
}
