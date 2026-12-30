import { useLayoutEffect, useMemo, useRef, useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  bringFocus,
  FrameCanvas,
  EditorSurface,
  ItemStepper,
  PanelSection,
  Select,
  Toolbar,
} from "@flame/ui";
import type { Frame } from "../contracts/content";
import {
  slideLayoutSchema,
  type ElementView,
  type SlideLayout,
  type SlideView,
} from "../contracts/layouts";
import { METHODS } from "../contracts/methods";
import type { DocumentRead } from "./types";
import type { Draft, DraftUpdate } from "./live-draft";
import {
  CopyLink,
  useFocus,
  useHandoff,
  useLiveEditor,
  type LiveEditor,
  type LiveState,
} from "./live";
import {
  mergeSuggestion,
  preview,
  reconcile,
  record,
  revert,
  type SlideOperation,
} from "./slides-draft";
import {
  canvasItem,
  describeSlideObject,
  elementChoice,
  EMU_PER_INCH,
  slideChoice,
  slideComment,
  slideTarget,
  type SlideTarget,
} from "./slides-presentation";
import { Comments } from "./comments";
import { slideSuggestion, savedElement } from "./slides-revisions";
import { DraftReview } from "./draft-review";
import { Suggestions } from "./suggestions";
import { RevisionChanges, SlideChanges } from "./changes";
import { SlideAdditions, useInsertion } from "./slides-additions";
import type { Focus } from "./targets";
import {
  ElementInspector,
  SlideInspector,
  selectionReference,
} from "./slides-inspector";

// A reference always names the saved revision, never unsaved draft values.
function SelectionActions({
  state,
  live,
  handoff,
  saved,
  element,
  original,
  t,
}: {
  state: LiveState;
  live: LiveEditor<SlideLayout, SlideOperation>;
  handoff: ReturnType<typeof useHandoff>;
  saved: SlideView | undefined;
  element: ElementView | undefined;
  original: ElementView | undefined;
  t: Translate;
}) {
  return (
    <Toolbar label={t("handoff.add")}>
      {saved &&
        handoff.menu(() => selectionReference(saved, original, t), live.dirty)}
      <CopyLink
        state={state}
        live={live}
        object={element?.id ?? saved?.id}
        t={t}
      />
    </Toolbar>
  );
}

export function SlideStudio({
  state,
  document,
  draft,
  onDraft,
  link,
  dateTime,
  t,
}: {
  state: LiveState;
  document: DocumentRead;
  draft: Draft<SlideOperation> | undefined;
  onDraft(update: DraftUpdate<SlideOperation>): void;
  link?: Focus;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  // Slide and element identities survive revisions, so an open field carries
  // over to the next revision.
  const live = useLiveEditor(state, {
    document,
    draft,
    onDraft,
    method: METHODS.slides,
    schema: slideLayoutSchema,
    holding: false,
  });
  const { setDraft, editedDraft, editable, dirty, apply, undo, restructure } =
    live;
  const change = (operation: SlideOperation, target?: ElementView) =>
    apply((current) => record(current, operation, target));
  const [selection, setSelection] = useState<SlideTarget>();
  const handoff = useHandoff(state, live.document, t);
  const select = (target: SlideTarget) => {
    setSelection(target);
    handoff.clear();
  };
  const editor = useRef<HTMLDivElement>(null);
  const selectedControl = useRef<HTMLButtonElement>(null);
  const savedLayout = live.read?.value;
  const layout = useMemo(
    () =>
      savedLayout && editedDraft
        ? preview(savedLayout, editedDraft.operations)
        : savedLayout,
    [savedLayout, editedDraft],
  );
  const slide =
    layout?.slides.find((entry) => entry.id === selection?.slide) ??
    layout?.slides[0];
  const element = slide?.elements.find(
    (entry) => entry.id === selection?.element,
  );
  const original = savedElement(savedLayout, element?.id);
  const savedSlide = savedLayout?.slides.find(
    (entry) => entry.id === slide?.id,
  );
  const changed = (target: ElementView) =>
    !!editedDraft?.operations.some(
      (operation) =>
        operation.id === target.id ||
        target.text.some((run) => run.id === operation.id),
    );

  const setFrame = (id: string, frame: Frame) => {
    const source = savedElement(savedLayout, id)?.frame;
    if (source) change({ type: "setFrame", id, expect: source, frame });
  };
  const setText = (id: string, expect: string, text: string) =>
    change({ type: "replaceText", id, expect, text });
  const remove = (target: ElementView) => {
    change({ type: "deleteElement", id: target.id }, target);
    if (slide) locate({ slide: slide.id });
  };
  const insert = useInsertion(live, savedLayout, (slide, added) => {
    select({ slide, element: added });
  });
  const isCurrent = live.viewed === live.head;
  const additions = savedSlide && savedLayout && (
    <SlideAdditions
      layout={savedLayout}
      slide={savedSlide}
      disabled={!editable}
      isUnsaved={dirty}
      onInsert={insert}
      t={t}
    />
  );
  const move = (offset: number) => {
    if (!layout || !slide) return;
    const ids = layout.slides.map((entry) => entry.id);
    const index = ids.indexOf(slide.id);
    const target = index + offset;
    if (target < 0 || target >= ids.length) return;
    [ids[index], ids[target]] = [ids[target]!, ids[index]!];
    // Unless it was chosen, the slide shown is the first one, whichever that is.
    select({ slide: slide.id });
    void restructure([{ type: "reorderSlides", ids }]);
  };
  const deleteSlide = () => {
    if (!layout || !slide) return;
    const { id } = slide;
    const index = layout.slides.indexOf(slide);
    const neighbour = layout.slides[index + 1] ?? layout.slides[index - 1];
    void restructure([{ type: "deleteSlide", id }])?.then((revision) => {
      if (!revision || !neighbour) return;
      setSelection((current) =>
        current?.slide === id ? { slide: neighbour.id } : current,
      );
    });
  };
  const locate = (target: SlideTarget) => {
    bringFocus(editor.current);
    select(target);
  };
  useFocus(link, savedLayout && live.viewed, (object) =>
    locate(slideTarget(object)),
  );
  const selected = element?.id ?? slide?.id;
  useLayoutEffect(() => {
    const region = editor.current;
    if (
      region &&
      region.ownerDocument.activeElement === region &&
      (selection?.element ?? selection?.slide) === selected
    ) {
      selectedControl.current?.focus();
    }
  }, [selection, selected]);
  const reference = (
    <SelectionActions
      state={state}
      live={live}
      handoff={handoff}
      saved={savedSlide}
      element={element}
      original={original}
      t={t}
    />
  );

  return (
    <>
      <PanelSection aria-label={t("slides.title")}>
        <DraftReview
          t={t}
          live={live}
          editor={editor}
          reconcile={reconcile}
          describe={(operation, base) => {
            const change = slideSuggestion(operation, base, t);
            return operation.type === "deleteElement"
              ? { ...change, revised: t("slides.kind.deleted") }
              : change;
          }}
        />
        <Suggestions
          state={state}
          live={live}
          merge={mergeSuggestion}
          describe={(operation, base) => slideSuggestion(operation, base, t)}
          dateTime={dateTime}
          t={t}
        />
        {layout && slide && (
          <EditorSurface
            ref={editor}
            label={t("slides.title")}
            onUndo={undo}
            onClearSelection={
              element ? () => locate({ slide: slide.id }) : undefined
            }
            inspector={
              <>
                {slide.elements.length > 0 && (
                  <Select
                    ref={element ? selectedControl : undefined}
                    aria-label={t("slides.elements")}
                    value={element?.id ?? slide.id}
                    onValueChange={(id) =>
                      select({
                        slide: slide.id,
                        element: id === slide.id ? undefined : id,
                      })
                    }
                    search={{
                      label: t("slides.findElement"),
                      empty: t("common.noMatches"),
                    }}
                    options={[
                      { value: slide.id, label: t("slides.whole") },
                      ...slide.elements.map((entry) =>
                        elementChoice(entry, changed(entry), t),
                      ),
                    ]}
                  />
                )}
                {element ? (
                  <ElementInspector
                    key={element.id}
                    t={t}
                    element={element}
                    original={original}
                    isCurrent={isCurrent}
                    editable={editable}
                    revertible={!!original && changed(element)}
                    reference={reference}
                    onFrame={(frame) => setFrame(element.id, frame)}
                    onText={setText}
                    onChart={(expect, data) =>
                      change({
                        type: "setChartData",
                        id: element.id,
                        expect,
                        data,
                      })
                    }
                    onLegend={(expect, position) =>
                      change({
                        type: "setChartLegend",
                        id: element.id,
                        expect,
                        position,
                      })
                    }
                    onDelete={() => remove(element)}
                    onRevert={() => {
                      if (original) {
                        setDraft((current) =>
                          current?.base === live.viewed
                            ? revert(current, original)
                            : current,
                        );
                      }
                    }}
                  />
                ) : (
                  <SlideInspector
                    t={t}
                    slide={slide}
                    saved={savedSlide}
                    slideCount={layout.slides.length}
                    revision={live.document.revision.id}
                    isCurrent={isCurrent}
                    editable={editable}
                    dirty={dirty}
                    reference={reference}
                    additions={additions}
                    onText={setText}
                    onMove={move}
                    onDuplicate={() =>
                      insert([{ type: "duplicateSlide", id: slide.id }])
                    }
                    onDelete={deleteSlide}
                  />
                )}
                {handoff.status}
              </>
            }
          >
            <ItemStepper
              ref={element ? undefined : selectedControl}
              items={layout.slides.map((entry) => slideChoice(entry, t))}
              value={slide.id}
              onValueChange={(id) => select({ slide: id })}
              labels={{
                current: t("slides.list"),
                previous: t("slides.previous"),
                next: t("slides.next"),
              }}
              search={{ label: t("slides.find"), empty: t("common.noMatches") }}
            />
            <FrameCanvas
              key={slide.id}
              label={t("slides.canvas", { number: slide.number })}
              description={editable ? t("slides.keyboard") : undefined}
              width={layout.width}
              height={layout.height}
              items={slide.elements.map((entry) => canvasItem(entry, t))}
              selectedKey={element?.id}
              onSelectionChange={(id) =>
                id === null
                  ? locate({ slide: slide.id })
                  : select({ slide: slide.id, element: id })
              }
              step={EMU_PER_INCH / 10}
              onFrameChange={editable ? setFrame : undefined}
              onDelete={editable && element ? () => remove(element) : undefined}
            />
          </EditorSurface>
        )}
      </PanelSection>
      {savedLayout && savedSlide && (
        <Comments
          state={state}
          editor={editor}
          document={live.document}
          selection={slideComment(savedSlide, element?.id, t)}
          describe={(object) => describeSlideObject(savedLayout, object, t)}
          dateTime={dateTime}
          t={t}
        />
      )}
      <RevisionChanges live={live} dateTime={dateTime} t={t}>
        {(before, after) => (
          <SlideChanges before={before} after={after} onOpen={locate} t={t} />
        )}
      </RevisionChanges>
    </>
  );
}
