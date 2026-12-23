import { memo, useLayoutEffect, useMemo, useRef, useState } from "react";
import * as token from "@flame/ui/tokens.stylex";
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
      mount: number;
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
      // A replacement processor owns a fresh React tree, including any
      // open dialogs and unfinished native input from the old surface.
      const owner = entry;
      setView((last) => ({
        entry: owner,
        input,
        mount: last?.entry === owner ? last.mount : (last?.mount ?? 0) + 1,
      }));
    }, [input, locale]);
    if (!input || view?.input.identity !== input.identity) return null;
    const visible = view.entry;
    if (visible.failure || (!input.closed && input.status !== "running"))
      return (
        <RecordGroup>
          <p role="status">
            {t(
              visible.failure
                ? `block.${visible.failure.kind}`
                : "block.incomplete",
            )}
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
      return (
        <div role="status">
          <Skeleton style={{ height: "1.25em", width: "60%" }} />
          <Metadata>{t("block.preview")}</Metadata>
        </div>
      );
    return (
      <DisplaySurface
        key={view.mount}
        preferences={visible.preferences}
        surface={surface}
        context={context}
        locale={locale}
        t={t}
        bindings={visible.bindings}
        status={view.input.status}
      />
    );
  };
});

const DisplaySurface = memo(function DisplaySurface({
  surface,
  preferences,
  context,
  bindings,
  status,
  locale,
  t,
}: {
  surface: NonNullable<ExpressSurface["surface"]>;
  preferences: ExpressSurface["preferences"];
  context: SessionComponentContext;
  bindings: ExpressSurface["bindings"];
  status: AssistantBlockInput["status"];
  locale: string;
  t: Translate;
}) {
  const closed = bindings !== undefined;
  const playback = useRef<{ button: HTMLButtonElement; stop(): void } | null>(
    null,
  );
  function interrupt(event: React.SyntheticEvent) {
    const active = playback.current;
    if (active && !event.nativeEvent.composedPath().includes(active.button))
      active.stop();
  }
  const images = useMemo(() => {
    if (status === "incomplete") return "unavailable";
    return closed && status === "complete" ? imageReader(context) : "loading";
  }, [closed, status, context]);
  const operations = status === "complete" ? bindings?.operations : undefined;
  const notice = !closed
    ? "block.preview"
    : status === "incomplete"
      ? "block.stopped"
      : status === "running" && bindings.operations
        ? "block.wait"
        : undefined;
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
    <RecordGroup
      style={{
        minWidth: 0,
        fontSize: token.fontSize.uiMd,
        lineHeight: token.leading.body,
        overflowWrap: "anywhere",
      }}
    >
      {controller && <InteractionFeedback controller={controller} t={t} />}
      <div
        inert={!closed}
        aria-busy={!closed}
        onPointerDownCapture={interrupt}
        onKeyDownCapture={interrupt}
      >
        <CatalogDisplay
          value={{
            controller,
            preview: !closed,
            playback,
            preferences,
            keyedLists: bindings?.keyedLists,
            t,
            locale,
            images,
          }}
        >
          {/* Only checks need to rebind forward references on close. */}
          <A2uiSurface
            key={bindings?.hasChecks ? "checked" : "live"}
            surface={surface}
          />
        </CatalogDisplay>
      </div>
      {notice && (
        <div role="status">
          <Metadata>{t(notice)}</Metadata>
        </div>
      )}
    </RecordGroup>
  );
});
