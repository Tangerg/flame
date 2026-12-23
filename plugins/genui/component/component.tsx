import { memo, useLayoutEffect, useMemo, useRef, useState } from "react";
import { A2uiSurface } from "@a2ui/react";
import {
  defineComponent,
  useTranslator,
  type AssistantBlockInput,
  type SessionComponentContext,
  type SessionComponentProps,
  type Translate,
} from "@flame/component-sdk";
import {
  CodeBlock,
  Disclosure,
  DocumentBody,
  Metadata,
  RecordGroup,
  Skeleton,
} from "@flame/ui";
import { ExpressSurface, type BlockEdits } from "./expressSurface";
import { InteractionController } from "./interactionController";
import { InteractionFeedback } from "./interaction";
import { imageReader } from "./imageReader";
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

export const GenUIBlock = defineComponent<
  AssistantBlockInput,
  unknown,
  SessionComponentContext
>((source) => {
  const snapshots = new WeakMap<object, BlockEdits>();
  return function GenUIBlock({
    context,
    input,
    locale,
  }: SessionComponentProps<AssistantBlockInput>) {
    const t = useTranslator(CATALOGS, locale);
    const active = useRef<ExpressSurface | undefined>(undefined);
    const [view, setView] = useState<{
      entry: ExpressSurface;
      input: AssistantBlockInput;
    }>();
    const identity = input?.identity;
    useLayoutEffect(() => {
      if (!identity || source.signal.aborted) return;
      const release = () => {
        const entry = active.current;
        if (!entry) return;
        active.current = undefined;
        const saved = !source.signal.aborted && entry.edits();
        if (saved) snapshots.set(identity, saved);
        entry.dispose();
      };
      source.signal.addEventListener("abort", release, { once: true });
      return () => {
        source.signal.removeEventListener("abort", release);
        release();
      };
    }, [identity, locale]);
    useLayoutEffect(() => {
      if (!input || source.signal.aborted) return;
      let entry = active.current;
      if (!entry?.accepts(input)) {
        entry?.dispose();
        entry = new ExpressSurface(locale);
        active.current = entry;
      }
      const saved = snapshots.get(input.identity);
      if (saved) snapshots.delete(input.identity);
      entry.update(input, saved);
      setView({ entry, input });
    }, [input, locale]);
    if (!input || view?.input.identity !== input.identity) return null;
    const visible = view.entry;
    if (
      visible.failure ||
      input.status === "incomplete" ||
      (input.status === "complete" && !input.closed)
    )
      return (
        <RecordGroup>
          <p role="status">
            {t(visible.failure ? "block.invalid" : "block.incomplete")}
          </p>
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                {t("block.source")}
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                {visible.failure && (
                  <Metadata>
                    <code>
                      {visible.failure.kind} · {visible.failure.detail}
                    </code>
                  </Metadata>
                )}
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
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        </RecordGroup>
      );
    const surface = visible.surface;
    if (!surface?.componentsModel.has(surface.rootId))
      return <Skeleton style={{ height: "1.25em", width: "60%" }} />;
    return (
      <DisplaySurface
        surface={surface}
        context={context}
        locale={locale}
        t={t}
        bindings={visible.bindings}
        complete={view.input.status === "complete"}
      />
    );
  };
});

const DisplaySurface = memo(function DisplaySurface({
  surface,
  context,
  bindings,
  complete,
  locale,
  t,
}: {
  surface: NonNullable<ExpressSurface["surface"]>;
  context: SessionComponentContext;
  bindings: ExpressSurface["bindings"];
  complete: boolean;
  locale: string;
  t: Translate;
}) {
  const closed = bindings !== undefined;
  const readImage = useMemo(
    () => (closed && complete ? imageReader(context) : undefined),
    [closed, complete, context],
  );
  const operations = complete ? bindings?.operations : undefined;
  const [controller, setController] = useState<InteractionController>();
  useLayoutEffect(() => {
    if (!operations || surface.disposed || context.signal.aborted) {
      setController(undefined);
      return;
    }
    const interactions = new InteractionController(
      context,
      surface,
      operations,
    );
    setController(interactions);
    return () => interactions.dispose();
  }, [context, surface, operations]);
  return (
    <DocumentBody>
      <RecordGroup>
        {controller && <InteractionFeedback controller={controller} t={t} />}
        <div inert={!closed} aria-busy={!closed}>
          <CatalogDisplay
            value={{
              controller,
              preview: !closed,
              keyedLists: bindings?.keyedLists,
              t,
              locale,
              readImage,
            }}
          >
            {/* Only checks need to rebind forward references on close. */}
            <A2uiSurface
              key={bindings?.hasChecks ? "checked" : "live"}
              surface={surface}
            />
          </CatalogDisplay>
        </div>
      </RecordGroup>
    </DocumentBody>
  );
});
