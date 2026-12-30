import { useSyncExternalStore, type ComponentPropsWithRef, type MouseEvent } from "react";
import { flushSync } from "react-dom";

function subscribe(notify: () => void) {
  window.addEventListener("popstate", notify);
  return () => window.removeEventListener("popstate", notify);
}

export function useHref(): string {
  return useSyncExternalStore(subscribe, () => window.location.href);
}

/** Changes what the current page shows, without a step in the history. */
export function amend(url: string) {
  window.history.replaceState(null, "", url);
  window.dispatchEvent(new PopStateEvent("popstate"));
}

/** Opens a page of the site. Back and forward keep the scroll position the browser recorded. */
export function visit(url: string) {
  window.history.pushState(null, "", url);
  flushSync(() => window.dispatchEvent(new PopStateEvent("popstate")));
  if (!window.location.hash) window.scrollTo(0, 0);
  if (document.activeElement === document.body) {
    document.querySelector<HTMLElement>("main")?.focus({ preventScroll: true });
  }
}

/** Leaves a click with a modifier to the browser, which opens the page in a new tab. */
export function follow(event: MouseEvent, url: string) {
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
    return;
  }
  event.preventDefault();
  visit(url);
}

export function PageLink({
  href,
  ...props
}: Omit<ComponentPropsWithRef<"a">, "onClick" | "href"> & { href: string }) {
  return <a {...props} href={href} onClick={(event) => follow(event, href)} />;
}
