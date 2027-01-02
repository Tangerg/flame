import { createElement } from "react";
import { createRoot } from "react-dom/client";
import { Failure } from "./failure";

try {
  await import("./scenarios/fixtureRuntime");
} catch (error) {
  const container = document.getElementById("root");
  if (!container) throw error;
  // Preserve normal fixture CSS ordering; only failed admission needs this fallback load.
  await Promise.all([import("@flame/ui/styles.css"), import("@/styles/globals.css")]);
  // The scenario may have failed after it took the container for its own root.
  const place = document.createElement("div");
  container.replaceChildren(place);
  createRoot(place).render(createElement(Failure, { error }));
}
