import { useEffect, useLayoutEffect, useMemo, useState } from "react";
import { A2uiSurface } from "@a2ui/react";
import {
  defineComponent,
  useTranslator,
  type AssistantBlockInput,
  type ComponentContext,
  type PluginComponentProps,
  type Translate,
} from "@flame/component-sdk";
import { CodeBlock, DocumentBody, RecordGroup } from "@flame/ui";
import { ExpressSurface } from "./expressSurface";
import { InteractionController } from "./interactionController";
import { InteractionFeedback } from "./interaction";
import { CatalogDisplay } from "./display";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export const GenUIBlock = defineComponent<AssistantBlockInput>((source) => {
  const entries = new Map<string, ExpressSurface>();
  source.signal.addEventListener(
    "abort",
    () => {
      entries.forEach((entry) => entry.dispose());
      entries.clear();
    },
    { once: true },
  );
  return function GenUIBlock({
    context,
    input,
    locale,
  }: PluginComponentProps<AssistantBlockInput>) {
    const t = useTranslator(CATALOGS, locale);
    const [view, setView] = useState<{
      entry: ExpressSurface;
      input: AssistantBlockInput;
    }>();
    useLayoutEffect(() => {
      if (!input || source.signal.aborted) return;
      let entry = entries.get(input.id);
      if (!entry?.accepts(input)) {
        entry?.dispose();
        entry = new ExpressSurface();
        entries.set(input.id, entry);
      }
      entry.update(input);
      setView({ entry, input });
    }, [input]);
    if (!input || !view) return null;
    const visible = view.entry;
    if (
      visible.invalid ||
      input.status === "incomplete" ||
      (input.status === "complete" && !input.closed)
    )
      return (
        <RecordGroup>
          <p role="status">
            {t(visible.invalid ? "block.invalid" : "block.incomplete")}
          </p>
          <CodeBlock
            caption={input.language}
            label={input.language}
            labels={{
              copy: t("code.copy"),
              wrap: t("code.wrap"),
              unwrap: t("code.unwrap"),
            }}
          >
            {input.text}
          </CodeBlock>
        </RecordGroup>
      );
    return (
      <DisplaySurface
        entry={visible}
        context={context}
        t={t}
        closed={view.input.closed}
        settled={view.input.closed && view.input.status === "complete"}
      />
    );
  };
});

function DisplaySurface({
  entry,
  context,
  closed,
  settled,
  t,
}: {
  entry: ExpressSurface;
  context: ComponentContext;
  closed: boolean;
  settled: boolean;
  t: Translate;
}) {
  const [inputs] = useState(
    () => new Map<HTMLInputElement, (() => void) | undefined>(),
  );
  const controller = useMemo(
    () => new InteractionController(context, entry),
    [context, entry],
  );
  useEffect(() => {
    if (!settled) return;
    const unmount = entry.mount(controller);
    const disconnect = controller.connect();
    return () => {
      disconnect();
      unmount();
    };
  }, [entry, controller, settled]);
  const surface = entry.surface;
  if (!surface?.componentsModel.has(surface.rootId)) return null;
  return (
    <DocumentBody>
      <RecordGroup>
        {settled && <InteractionFeedback controller={controller} t={t} />}
        <div inert={!closed} aria-busy={!closed}>
          <CatalogDisplay value={{ controller, t, inputs }}>
            {/* Resolve forward references in checks once the graph is complete. */}
            <A2uiSurface
              key={closed ? "closed" : "preview"}
              surface={surface}
            />
          </CatalogDisplay>
        </div>
      </RecordGroup>
    </DocumentBody>
  );
}
