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
  SourceDetails,
  CodeBlock,
  CopyButton,
  RecordHeading,
  Disclosure,
  Metadata,
  Playback,
  RecordGroup,
  Skeleton,
} from "@flame/ui";
import {
  ExpressSurface,
  type BlockEdits,
  type SurfaceView,
} from "./expressSurface";
import { DisplayCatalog } from "./renderingCatalog";
import { genuiTiming } from "../contracts/timing";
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

function repairRequest(
  failure: NonNullable<SurfaceView["failure"]>,
  t: Translate,
) {
  // An SDK path or policy detail can contain model text. Only the category
  // and numeric source position may travel with the translated instructions.
  const request = t("block.repairRequest", {
    reason: [failure.kind, failure.position].filter(Boolean).join(" · "),
  });
  if (failure.kind === "catalog") {
    return `${request}\n${t("block.checkCatalog")}`;
  }
  if (failure.kind === "syntax" || failure.kind === "binding") {
    return `${request}\n${t("block.checkExpress")}`;
  }
  return request;
}

/** Renders one assistant fence with its own draft and access to the current installation. */
export const GenUIBlock = defineComponent<
  AssistantBlockInput,
  unknown,
  SessionComponentContext
>(({ signal }) => {
  const kept: Kept = { catalogs: new Map(), edits: new WeakMap(), signal };
  return (props) => <GeneratedBlock {...props} kept={kept} />;
});

/**
 * Only component definitions, locale functions and the edits of a block out of
 * sight outlive it. Message processors, data and action authority belong to
 * each surface.
 */
interface Kept {
  readonly catalogs: Map<string, DisplayCatalog>;
  readonly edits: WeakMap<object, BlockEdits>;
  readonly signal: AbortSignal;
}

function GeneratedBlock({
  context,
  input,
  locale,
  kept,
}: SessionComponentProps<AssistantBlockInput> & { kept: Kept }) {
  const { catalogs, edits, signal } = kept;
  const t = useTranslator(CATALOGS, locale);
  const active = useRef<ExpressSurface | undefined>(undefined);
  const [drawn, setDrawn] = useState<{
    entry: ExpressSurface;
    view: SurfaceView;
    mount: number;
    input: AssistantBlockInput;
  }>();
  const identity = input?.identity;
  useLayoutEffect(() => {
    if (!identity || signal.aborted) return;
    const release = () => {
      const entry = active.current;
      if (!entry) return;
      active.current = undefined;
      const saved = !signal.aborted && entry.edits();
      if (saved) edits.set(identity, saved);
      entry.dispose();
    };
    signal.addEventListener("abort", release, { once: true });
    return () => {
      signal.removeEventListener("abort", release);
      release();
    };
  }, [identity, locale, edits, signal]);
  useLayoutEffect(() => {
    if (!input || signal.aborted) return;
    let entry = active.current;
    if (!entry?.accepts(input)) {
      entry?.dispose();
      let catalog = catalogs.get(locale);
      if (!catalog) {
        const timing = genuiTiming();
        catalog = new DisplayCatalog(locale);
        catalogs.set(locale, catalog);
        timing?.("display");
      }
      entry = new ExpressSurface(catalog);
      active.current = entry;
    }
    const saved = edits.get(input.identity);
    if (saved) edits.delete(input.identity);
    entry.update(input, saved);
    // A replacement processor owns a fresh React tree, including any
    // open dialogs and unfinished native input from the old surface.
    const owner = entry;
    const view = owner.view();
    setDrawn((last) => ({
      entry: owner,
      view,
      input,
      mount: last?.entry === owner ? last.mount : (last?.mount ?? 0) + 1,
    }));
  }, [input, locale, catalogs, edits, signal]);
  if (!input || drawn?.input.identity !== input.identity) return null;
  const { closed, status } = drawn.input;
  const { surface, failure, unsent, ...access } = drawn.view;
  const running = !closed && status === "running";
  const readOnly = !!failure || (!closed && !running);
  const display = surface && (
    <DisplaySurface
      key={drawn.mount}
      {...access}
      surface={surface}
      context={context}
      locale={locale}
      t={t}
      status={status}
      readOnly={readOnly}
      closed={closed}
    />
  );
  // A partial error does not diagnose the final source. Revoke writes
  // immediately, including in open dialogs and active playback sessions.
  if (readOnly && (!running || failure?.kind === "capacity")) {
    return (
      <RecordGroup>
        <p role="status">
          {t(failure ? `block.${failure.kind}` : "block.incomplete")}
        </p>
        {display}
        {unsent && (
          <SourceDetails
            summary={t("block.unsent")}
            labels={codeLabels(t, t("common.copyDetails"))}
            language="json"
          >
            {() => JSON.stringify(unsent, null, 2)}
          </SourceDetails>
        )}
        <Disclosure summary={t("block.source")}>
          {failure && (
            <RecordHeading
              title={
                <code>
                  {failure.kind} · {failure.detail}
                </code>
              }
              controls={
                input.closed &&
                input.status === "complete" && (
                  <CopyButton
                    material={repairRequest(failure, t)}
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
  return (
    display || (
      <div role="status">
        <Skeleton aria-busy="true" style={{ height: "1.25em", width: "60%" }} />
        <Metadata>{t("block.preview")}</Metadata>
      </div>
    )
  );
}

const DisplaySurface = memo(function DisplaySurface({
  surface,
  preferences,
  context,
  bindings,
  edit,
  readOnly,
  closed,
  status,
  locale,
  t,
}: {
  surface: NonNullable<SurfaceView["surface"]>;
  preferences: SurfaceView["preferences"];
  context: SessionComponentContext;
  bindings: SurfaceView["bindings"];
  edit: SurfaceView["edit"];
  readOnly: boolean;
  closed: boolean;
  status: AssistantBlockInput["status"];
  locale: string;
  t: Translate;
}) {
  const [interaction, setInteraction] = useState<typeof bindings>();
  const images = useMemo(() => {
    if (readOnly || status === "incomplete") return "unavailable";
    return closed && status === "complete" ? imageReader(context) : "loading";
  }, [readOnly, closed, status, context]);
  const operations =
    !readOnly && status === "complete" ? bindings?.operations : undefined;
  const notice =
    !closed || readOnly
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
    <div
      style={{
        minWidth: 0,
        fontSize: token.fontSize.uiMd,
        lineHeight: token.leading.body,
        overflowWrap: "anywhere",
      }}
    >
      <RecordGroup>
        {readOnly && <Metadata>{t("block.readOnly")}</Metadata>}
        {controller && !activeButton && (
          <InteractionFeedback controller={controller} t={t} />
        )}
        <Playback
          data-genui-closed={closed}
          data-genui-state={
            readOnly ? "readonly" : closed ? status : "streaming"
          }
          suppressTransitions={
            readOnly || (!closed && (!interaction || bindings !== interaction))
          }
          onInteract={() => {
            if (!closed && !readOnly) setInteraction(bindings);
          }}
        >
          <CatalogDisplay
            value={{
              controller,
              activeButton,
              setActiveButton,
              bindings,
              readOnly,
              edit,
              preferences,
              t,
              locale,
              images,
            }}
          >
            <A2uiSurface key={readOnly ? "frozen" : "live"} surface={surface} />
          </CatalogDisplay>
        </Playback>
        {notice && (
          <div role="status">
            <Metadata>{t(notice)}</Metadata>
          </div>
        )}
      </RecordGroup>
    </div>
  );
});
