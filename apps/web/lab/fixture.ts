import * as stylex from "@stylexjs/stylex";
import { FAILURE_TITLE_ID, failurePresentation, failureRootProps, failureStyles } from "./failure";
import { messages } from "./messages";

try {
  await import("./scenarios/fixtureRuntime");
} catch (error) {
  const root = document.getElementById("root");
  if (!root) throw error;
  // Preserve normal fixture CSS ordering; only failed admission needs this fallback load.
  await Promise.all([import("@flame/ui/styles.css"), import("@/styles/globals.css")]);
  const failure = failurePresentation(new URLSearchParams(window.location.search));
  const reader = document.createElement("main");
  reader.className = failureRootProps.className ?? "";
  for (const [name, value] of Object.entries(failure.variables)) {
    reader.style.setProperty(name, value);
  }
  reader.style.colorScheme = failure.scheme;
  reader.lang = failure.locale;
  reader.setAttribute("role", "alert");
  reader.setAttribute("aria-labelledby", FAILURE_TITLE_ID);
  const title = document.createElement("h1");
  title.id = FAILURE_TITLE_ID;
  title.className = stylex.props(failureStyles.heading).className ?? "";
  title.textContent = messages.renderError[failure.locale];
  const detail = document.createElement("pre");
  detail.className = stylex.props(failureStyles.detail).className ?? "";
  detail.textContent = error instanceof Error ? error.message : String(error);
  const recovery = document.createElement("a");
  recovery.className = stylex.props(failureStyles.recovery).className ?? "";
  recovery.href = failure.href;
  recovery.textContent = messages.restart[failure.locale];
  reader.append(title, detail, recovery);
  root.replaceChildren(reader);
}
