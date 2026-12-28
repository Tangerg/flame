import { memo, useLayoutEffect, useMemo, useRef, useState } from "react";
import * as token from "@flame/ui/tokens.stylex";
import { A2uiSurface } from "@a2ui/react";
import {
  codeLabels,
  defineComponent,
  useTranslator,
  type AssistantBlockInput,
  type SessionComponentContext,
  type SessionComponentProps,
  type Translate,
} from "@flame/component-sdk";
import {
  CodeBlock,
  CopyButton,
  RecordHeading,
  Disclosure,
  Metadata,
  RecordGroup,
  Skeleton,
} from "@flame/ui";
import { ExpressSurface, type BlockEdits } from "./expressSurface";
import { InteractionController } from "./interactionController";
import { InteractionFeedback } from "./interaction";
import { imageReader } from "./imageReader";
import { CatalogDisplay, type ActivePlayback } from "./display";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

function repairRequest(
  failure: NonNullable<ExpressSurface["failure"]>,
  t: Translate,
) {
  // An SDK path or policy detail can contain model text. Only the category
  // and numeric source position may travel with the translated instructions.
  const request = t("block.repairRequest", {
    reason: [failure.kind, failure.position].filter(Boolean).join(" · "),
  });
  if (failure.kind === "catalog")
    return `${request}\n${t("block.checkCatalog")}`;
  if (failure.kind === "syntax" || failure.kind === "binding")
    return `${request}\n${t("block.checkExpress")}`;
  return request;
}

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
    // Only the sealed source can diagnose an incomplete expression. Capacity
    // limits still stop preview immediately, even if more text will arrive.
    const preview = !input.closed && input.status === "running";
    if (
      (visible.failure && (!preview || visible.failure.kind === "capacity")) ||
      (!input.closed && !preview)
    ) {
      const unsent = visible.unsent;
      return (
        <RecordGroup>
          <p role="status">
            {t(
              visible.failure
                ? `block.${visible.failure.kind}`
                : "block.incomplete",
            )}
          </p>
          {unsent && (
            <Disclosure summary={t("block.unsent")}>
              <CodeBlock
                caption="json"
                label={t("block.unsent")}
                labels={codeLabels(t)}
              >
                {JSON.stringify(unsent, null, 2)}
              </CodeBlock>
            </Disclosure>
          )}
          <Disclosure summary={t("block.source")}>
            {visible.failure && (
              <RecordHeading
                title={
                  <code>
                    {visible.failure.kind} · {visible.failure.detail}
                  </code>
                }
                actions={
                  input.closed &&
                  input.status === "complete" && (
                    <CopyButton
                      material={repairRequest(visible.failure, t)}
                      label={t("block.copyRepair")}
                      copiedLabel={t("common.copied")}
                    />
                  )
                }
              />
            )}
            <CodeBlock
              caption={input.language}
              label={input.language}
              labels={codeLabels(t)}
            >
              {input.text}
            </CodeBlock>
          </Disclosure>
        </RecordGroup>
      );
    }
    const surface = visible.failure ? undefined : visible.surface;
    if (!surface?.componentsModel.has(surface.rootId))
      return (
        <div role="status">
          <Skeleton
            aria-busy="true"
            style={{ height: "1.25em", width: "60%" }}
          />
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
        edit={visible.edit}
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
  edit,
  status,
  locale,
  t,
}: {
  surface: NonNullable<ExpressSurface["surface"]>;
  preferences: ExpressSurface["preferences"];
  context: SessionComponentContext;
  bindings: ExpressSurface["bindings"];
  edit: ExpressSurface["edit"];
  status: AssistantBlockInput["status"];
  locale: string;
  t: Translate;
}) {
  const closed = bindings?.closed === true;
  const [playback, setPlayback] = useState<ActivePlayback>();
  const [dragging, setDragging] = useState(false);
  function interrupt(event: React.SyntheticEvent) {
    if (playback && !event.nativeEvent.composedPath().includes(playback.button))
      setPlayback(undefined);
  }
  useLayoutEffect(() => {
    if (!dragging) return;
    const stop = () => setDragging(false);
    // Range controls can finish their gesture outside this block.
    window.addEventListener("pointerup", stop, true);
    window.addEventListener("pointercancel", stop, true);
    window.addEventListener("blur", stop);
    return () => {
      window.removeEventListener("pointerup", stop, true);
      window.removeEventListener("pointercancel", stop, true);
      window.removeEventListener("blur", stop);
    };
  }, [dragging]);
  const images = useMemo(() => {
    if (status === "incomplete") return "unavailable";
    return closed && status === "complete" ? imageReader(context) : "loading";
  }, [closed, status, context]);
  const operations = status === "complete" ? bindings?.operations : undefined;
  const notice = !closed
    ? undefined
    : status === "incomplete"
      ? "block.stopped"
      : status === "running" && bindings?.operations
        ? "block.wait"
        : undefined;
  const [controller, setController] = useState<InteractionController>();
  const [activeButton, setActiveButton] = useState<string>();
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
      {controller && !activeButton && (
        <InteractionFeedback controller={controller} t={t} />
      )}
      <div
        data-reduce-motion={
          !closed || dragging || playback?.continuous || undefined
        }
        onPointerDownCapture={interrupt}
        onPointerMoveCapture={(event) => {
          if (!dragging && event.isPrimary && event.buttons === 1)
            setDragging(true);
        }}
        onKeyDownCapture={interrupt}
      >
        <CatalogDisplay
          value={{
            controller,
            activeButton,
            setActiveButton,
            bindings,
            edit,
            playback,
            setPlayback,
            preferences,
            t,
            locale,
            images,
          }}
        >
          <A2uiSurface surface={surface} />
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
