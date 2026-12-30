import * as stylex from "@stylexjs/stylex";
import { createRoot } from "react-dom/client";
import { disposeOnHmr } from "@/lib/hmr";
import "@flame/ui/styles.css";
import "@/styles/globals.css";
import "@/styles/markdown.css";
import "@/styles/overlays.css";
import "./lab.css";
import { readAddress } from "./address";
import { createLabEnvironment } from "./environment";
import { FAILURE_TITLE_ID, failurePresentation, failureRootProps, failureStyles } from "./failure";
import { messages } from "./messages";
import { Showcase } from "./site/Showcase";

const container = document.getElementById("root");
if (!container) throw new Error("The lab has no root element");
const root = createRoot(container);

try {
  const environment = await createLabEnvironment(readAddress(window.location));
  root.render(
    <environment.Wrapper>
      <Showcase environment={environment} />
    </environment.Wrapper>,
  );
  const dispose = () => {
    root.unmount();
    void environment.dispose();
  };
  window.addEventListener("pagehide", dispose, { once: true });
  disposeOnHmr(() => {
    window.removeEventListener("pagehide", dispose);
    dispose();
  });
} catch (error) {
  const failure = failurePresentation(new URLSearchParams(window.location.search));
  root.render(
    <main
      {...failureRootProps}
      style={failure.style}
      lang={failure.locale}
      aria-labelledby={FAILURE_TITLE_ID}
    >
      <h1 {...stylex.props(failureStyles.heading)} id={FAILURE_TITLE_ID}>
        {messages.renderError[failure.locale]}
      </h1>
      <pre {...stylex.props(failureStyles.detail)}>
        {error instanceof Error ? error.message : String(error)}
      </pre>
      <a {...stylex.props(failureStyles.recovery)} href={failure.href}>
        {messages.restart[failure.locale]}
      </a>
    </main>,
  );
}
