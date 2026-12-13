import type { BrowserPreview, OpenBrowserPreview } from "@flame/component-sdk";
import {
  callDesktop,
  DesktopMethods,
  PreviewChangedEvent,
  PreviewUpdateSchema,
} from "@/platform/desktop.generated";

type Binding = Parameters<typeof callDesktop>[0];
type Bounds = { x: number; y: number; width: number; height: number };
const hidden: Bounds = { x: 0, y: 0, width: 0, height: 0 };

// A native child sits above all DOM layers. Yield the entire rectangle if a
// dialog, menu, or another pane covers it, including across a shadow boundary.
function visibleBounds(viewport: HTMLElement): Bounds {
  if (
    document.hidden ||
    !viewport.isConnected ||
    !viewport.checkVisibility({ visibilityProperty: true, opacityProperty: true }) ||
    viewport.closest("[inert],[aria-hidden=true]")
  )
    return hidden;
  const { left, top, right, bottom } = viewport.getBoundingClientRect();
  const x = Math.ceil(left);
  const y = Math.ceil(top);
  const width = Math.floor(right) - x;
  const height = Math.floor(bottom) - y;
  if (width < 2 || height < 2 || x < 0 || y < 0 || right > innerWidth || bottom > innerHeight)
    return hidden;
  let target: Element = viewport;
  for (;;) {
    const root = target.getRootNode();
    if (!(root instanceof Document || root instanceof ShadowRoot)) return hidden;
    for (const surface of root.querySelectorAll(
      ":modal, [popover]:popover-open, [role=dialog]:not([aria-hidden=true]), [role=menu]:not([aria-hidden=true])",
    )) {
      if (!surface.contains(target) && surface.checkVisibility({ visibilityProperty: true }))
        return hidden;
    }
    const dx = Math.min(8, width / 2),
      dy = Math.min(8, height / 2);
    for (const px of [x + dx, x + width / 2, x + width - dx]) {
      for (const py of [y + dy, y + height / 2, y + height - dy]) {
        if (!target.contains(root.elementFromPoint(px, py))) return hidden;
      }
    }
    if (root instanceof Document) break;
    target = root.host;
  }
  return { x, y, width, height };
}

function followBounds(
  element: HTMLElement,
  signal: AbortSignal,
  place: (bounds: Bounds) => Promise<void>,
  failed: (error: unknown) => void,
) {
  let sent: Bounds | undefined;
  let scheduled = 0;
  let sending = false;
  const measure = async () => {
    scheduled = 0;
    if (signal.aborted || sending) return;
    try {
      const next = visibleBounds(element);
      if (
        sent &&
        sent.x === next.x &&
        sent.y === next.y &&
        sent.width === next.width &&
        sent.height === next.height
      )
        return;
      sending = true;
      await place(next);
      sent = next;
      schedule();
    } catch (error) {
      if (!signal.aborted) failed(error);
    } finally {
      sending = false;
    }
  };
  const schedule = () => {
    if (!scheduled && !signal.aborted) scheduled = requestAnimationFrame(measure);
  };
  const size = new ResizeObserver(schedule);
  size.observe(element);
  const intersection = new IntersectionObserver(schedule, { threshold: [0, 1] });
  intersection.observe(element);
  const mutations = new MutationObserver(schedule);
  let root = element.getRootNode();
  for (;;) {
    mutations.observe(root, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ["inert", "aria-hidden", "hidden", "open", "data-state", "style", "class"],
    });
    root.addEventListener("scroll", schedule, { capture: true, signal });
    root.addEventListener("toggle", schedule, { capture: true, signal });
    root.addEventListener("transitionend", schedule, { capture: true, signal });
    if (!(root instanceof ShadowRoot)) break;
    root = root.host.getRootNode();
  }
  window.addEventListener("resize", schedule, { signal });
  document.addEventListener("visibilitychange", measure, { signal });
  signal.addEventListener(
    "abort",
    () => {
      size.disconnect();
      intersection.disconnect();
      mutations.disconnect();
      cancelAnimationFrame(scheduled);
    },
    { once: true },
  );
  measure();
}

export function createBrowserPreview(binding: Binding): OpenBrowserPreview {
  return async (viewport, owner, update) => {
    owner.throwIfAborted();
    const view = new AbortController();
    const signal = AbortSignal.any([owner, view.signal]);
    const id = DesktopMethods.OpenBrowserPreview.result.parse(
      await callDesktop(binding, "OpenBrowserPreview"),
    );
    const close = () => callDesktop(binding, "ControlBrowserPreview", id, "close", "");
    if (signal.aborted) {
      await close();
      signal.throwIfAborted();
    }
    signal.addEventListener(
      "abort",
      () => {
        void close().catch((error) =>
          console.error("[desktop] close browser preview failed", error),
        );
      },
      { once: true },
    );
    window.addEventListener(
      PreviewChangedEvent,
      (event) => {
        if (!(event instanceof CustomEvent)) return;
        const parsed = PreviewUpdateSchema.parse(event.detail);
        if (parsed.id === id) update(parsed);
      },
      { signal },
    );
    followBounds(
      viewport,
      signal,
      async (bounds) => {
        await callDesktop(binding, "PlaceBrowserPreview", id, bounds);
      },
      (error) => {
        // A native child left at the previous bounds could intercept unrelated clicks.
        view.abort();
        update({ closed: true, error: String(error) });
      },
    );
    const preview: BrowserPreview = {
      async perform(command, value: string = "") {
        signal.throwIfAborted();
        await callDesktop(binding, "ControlBrowserPreview", id, command, value);
      },
    };
    return preview;
  };
}
