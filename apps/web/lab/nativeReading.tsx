import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { codeLabels, createTranslator } from "@flame/component-sdk";
import {
  Button,
  CodeBlock,
  Disclosure,
  FormField,
  Panel,
  PanelHeader,
  TextArea,
  useFieldVisibility,
  vocab,
  Input,
  Modal,
} from "@flame/ui";
import { createLabEnvironment } from "./environment";
import { disposeOnHmr } from "@/lib/hmr";
import "@flame/ui/styles.css";
import "@/styles/globals.css";

const environment = await createLabEnvironment({
  theme: "light",
  locale: "en",
  motion: "off",
  fontSize: 16,
});
const labels = codeLabels(createTranslator({}, "en"));
const source = Array.from({ length: 140 }, (_, index) => `const captured${index} = ${index};`).join(
  "\n",
);
function Acceptance() {
  const viewport = useRef<HTMLElement>(null);
  useFieldVisibility(viewport);
  const [panelGrowth, growPanel] = useState(false);
  const [dialogGrowth, growDialog] = useState(false);
  const [open, setOpen] = useState(false);
  const [commands, setCommands] = useState(0);
  return (
    <main
      style={{ height: "100dvh", display: "grid", gridTemplateRows: "auto minmax(0, 1fr)", gap: 8 }}
    >
      <nav aria-label="Native acceptance controls">
        <Button onClick={() => growPanel((value) => !value)} variant="ghost">
          Grow panel content
        </Button>
        <Button onClick={() => growDialog((value) => !value)} variant="ghost">
          Grow dialog content
        </Button>
        <Button onClick={() => setOpen(true)} variant="ghost">
          Open native dialog
        </Button>
      </nav>
      <section ref={viewport} data-native-panel style={{ overflow: "auto", minHeight: 0 }}>
        <Panel
          label="Native form"
          header={<PanelHeader title="Normal-flow fields" />}
          controls={<Input aria-label="Panel filter" placeholder="Filter" />}
        >
          <p style={{ height: panelGrowth ? 1100 : 120 }}>Captured content before the field.</p>
          <FormField label="Panel note">
            <TextArea rows={4} defaultValue="Keep the exact draft 保留" />
          </FormField>
          <Button onClick={() => setCommands((value) => value + 1)} variant="ghost">
            Record native command
          </Button>
          <p role="status">Recorded native commands: {commands}</p>
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                Native disclosure
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <Input aria-label="Disclosure note" defaultValue="Retained disclosure draft" />
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
          <CodeBlock label="Native code reader" language="typescript" labels={labels}>
            {source}
          </CodeBlock>
        </Panel>
      </section>
      <Modal open={open} onOpenChange={setOpen}>
        <Modal.Backdrop>
          <Modal.Container>
            <Modal.Dialog>
              <Modal.CloseTrigger aria-label="Close native dialog" />
              <Modal.Header>
                <Modal.Heading>{"Native field reading"}</Modal.Heading>
              </Modal.Header>
              <Modal.Body>
                <p style={{ height: dialogGrowth ? 1100 : 120, flexShrink: 0 }}>
                  Captured dialog content before the field.
                </p>
                <FormField label="Dialog note">
                  <TextArea rows={4} defaultValue="Keep the dialog draft 保留" />
                </FormField>
                <FormField label="Autosized note">
                  <TextArea defaultValue="Native field sizing" {...stylex.props(vocab.autosize)} />
                </FormField>
                <CodeBlock label="Dialog code reader" language="typescript" labels={labels}>
                  {source}
                </CodeBlock>
              </Modal.Body>
              <Modal.Footer>
                <Button onClick={() => setOpen(false)} variant="ghost">
                  Finish reading
                </Button>
              </Modal.Footer>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>
    </main>
  );
}
const root = createRoot(document.getElementById("root")!);
root.render(
  <environment.Wrapper>
    <Acceptance />
  </environment.Wrapper>,
);
const dispose = () => {
  root.unmount();
  void environment.dispose();
};
window.addEventListener("pagehide", dispose, { once: true });
disposeOnHmr(dispose);
