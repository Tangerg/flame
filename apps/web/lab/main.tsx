import { createRoot } from "react-dom/client";
import { disposeOnHmr } from "@/lib/hmr";
import "@flame/ui/styles.css";
import "@/styles/globals.css";
import "./lab.css";
import { readAddress } from "./address";
import { createLabEnvironment } from "./environment";
import { Failure } from "./failure";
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
  root.render(<Failure error={error} />);
}
