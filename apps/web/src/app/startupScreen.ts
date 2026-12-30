import type { Startup } from "@/lib/startup";

// What takes longer shows its own loading state in the open window.
const LONGEST_WAIT_MS = 2_000;

const screenOf = (document: Document) => document.getElementById("startup");

/** Shows the app in place of the mark that the document opens with. */
export function leaveStartupScreen(document: Document): void {
  const screen = screenOf(document);
  if (!screen || "leaving" in screen.dataset) return;
  screen.dataset.leaving = "";
  const fades = [screen, document.getElementById("root")!].flatMap((part) => part.getAnimations());
  void Promise.allSettled(fades.map(({ finished }) => finished)).then(() => screen.remove());
}

/** Keeps the app behind the mark until its first picture is complete. */
export function createStartupScreen(document: Document): Startup & {
  /** Says what the window waits for, should it take long. */
  explain(text: string): () => void;
} {
  const view = document.defaultView!;
  // The page itself is the first thing to wait for.
  let holds = 1;
  let arrived = false;
  const leave = () => {
    view.removeEventListener("keydown", swallow, true);
    leaveStartupScreen(document);
  };
  // A key cannot mean something that is not in sight yet.
  const swallow = (event: KeyboardEvent) => {
    if (event.metaKey || event.ctrlKey) return;
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  if (screenOf(document)) view.addEventListener("keydown", swallow, true);
  const release = () => {
    holds -= 1;
    // One part often gives way to the next within the same frame.
    view.requestAnimationFrame(() => {
      if (holds === 0) leave();
    });
  };
  return {
    hold() {
      holds += 1;
      return release;
    },
    arrive() {
      if (arrived) return;
      arrived = true;
      view.setTimeout(leave, LONGEST_WAIT_MS);
      release();
    },
    explain(text) {
      const line = document.createElement("p");
      line.setAttribute("role", "status");
      line.textContent = text;
      screenOf(document)?.append(line);
      return () => line.remove();
    },
  };
}
