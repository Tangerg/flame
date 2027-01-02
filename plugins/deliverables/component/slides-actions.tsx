import {
  ArrowLeft,
  ArrowRight,
  Copy,
  Ellipsis,
  Trash,
} from "@flame/icons/react";
import { useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Dropdown,
  Icon,
  MenuActions,
  MoreMenu,
  Toolbar,
  useActionConfirmation,
} from "@flame/ui";
import { ADDED_SHAPES, type Frame } from "../contracts/content";
import type { SlideLayout, SlideView } from "../contracts/layouts";
import { SavedButton } from "./live";
import type { Revision } from "./types";

type Insert = (operations: unknown[], within?: SlideView) => void;

/**
 * What an insertion added is selected once the editor shows the revision it
 * produced: the slide, or the element on the slide it was added to.
 */
export function useInsertion(
  live: {
    viewed: string;
    restructure(operations: unknown[]): Promise<Revision | undefined> | void;
  },
  saved: SlideLayout | undefined,
  select: (slide: string, element?: string) => void,
): Insert {
  const [inserted, setInserted] = useState<{
    revision: string;
    slide?: string;
    known: ReadonlySet<string>;
  }>();
  if (inserted && saved && live.viewed === inserted.revision) {
    setInserted(undefined);
    const ids = inserted.slide
      ? saved.slides
          .find((entry) => entry.id === inserted.slide)
          ?.elements.map((entry) => entry.id)
      : saved.slides.map((entry) => entry.id);
    const added = ids?.find((id) => !inserted.known.has(id));
    if (added && inserted.slide) {
      select(inserted.slide, added);
    } else if (added) {
      select(added);
    }
  }
  return (operations, within) => {
    if (!saved) return;
    const known = new Set(
      (within ? within.elements : saved.slides).map((entry) => entry.id),
    );
    void live.restructure(operations)?.then((revision) => {
      if (revision) {
        setInserted({ revision: revision.id, slide: within?.id, known });
      }
    });
  };
}

function centered(layout: SlideLayout, width: number, height: number): Frame {
  const w = Math.round(layout.width * width);
  const h = Math.round(layout.height * height);
  return {
    x: Math.round((layout.width - w) / 2),
    y: Math.round((layout.height - h) / 2),
    width: w,
    height: h,
  };
}

/** Tells the control whose command holds the page until its result is shown. */
function useStarted(isHeld: boolean) {
  const [isPending, setPending] = useState(false);
  if (isPending && !isHeld) setPending(false);
  const starts = (command: () => void) => () => {
    setPending(true);
    command();
  };
  return { isPending, starts };
}

function Additions({
  label,
  choices,
  isUnsaved,
  disabled,
  onAdd,
  t,
}: {
  label: string;
  choices: { id: string; label: string; operation: unknown }[];
  isUnsaved: boolean;
  disabled: boolean;
  onAdd(operation: unknown): void;
  t: Translate;
}) {
  const { isPending, starts } = useStarted(disabled);
  if (isUnsaved) {
    return (
      <SavedButton variant="tertiary" isUnsaved disabled={disabled} t={t}>
        {label}
      </SavedButton>
    );
  }
  return (
    <Dropdown>
      <Dropdown.Trigger>
        <Button variant="tertiary" disabled={disabled} isPending={isPending}>
          {label}
        </Button>
      </Dropdown.Trigger>
      <Dropdown.Popover aria-label={label}>
        <Dropdown.Menu>
          <MenuActions
            items={choices.map(({ operation, ...choice }) => ({
              ...choice,
              onClick: starts(() => onAdd(operation)),
            }))}
          />
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

function SlideMenu({
  slide,
  slideCount,
  revision,
  isUnsaved,
  disabled,
  onMove,
  onDuplicate,
  onDelete,
  t,
}: {
  slide: SlideView;
  slideCount: number;
  revision: string;
  isUnsaved: boolean;
  disabled: boolean;
  onMove(offset: number): void;
  onDuplicate(): void;
  onDelete(): void;
  t: Translate;
}) {
  const label = t("slides.slideActions");
  const { isPending, starts } = useStarted(disabled);
  const removable = !disabled && slideCount > 1;
  const removal = useActionConfirmation(
    {
      label: t("slides.deleteSlide"),
      title: t("slides.deleteSlide.confirm", { number: slide.number }),
      description: t("slides.deleteSlide.effect"),
      cancelLabel: t("common.cancel"),
      invalidated: t("slides.deleteSlide.changed"),
      onConfirm: starts(onDelete),
    },
    `${revision} ${slide.id}`,
    !removable,
  );
  return (
    <>
      {isUnsaved ? (
        <SavedButton
          isUnsaved
          isIconOnly
          size="sm"
          variant="ghost"
          aria-label={label}
          t={t}
        >
          <Icon glyph={Ellipsis} />
        </SavedButton>
      ) : (
        <MoreMenu label={label} isPending={isPending}>
          <MoreMenu.Item
            icon={ArrowLeft}
            label={t("slides.moveUp")}
            disabled={disabled || slide.number === 1}
            onClick={starts(() => onMove(-1))}
          />
          <MoreMenu.Item
            icon={ArrowRight}
            label={t("slides.moveDown")}
            disabled={disabled || slide.number === slideCount}
            onClick={starts(() => onMove(1))}
          />
          <MoreMenu.Item
            icon={Copy}
            label={t("slides.duplicate")}
            disabled={disabled}
            onClick={starts(onDuplicate)}
          />
          <MoreMenu.Item
            icon={Trash}
            label={t("slides.deleteSlide")}
            disabled={!removable}
            variant="danger"
            onAfterClose={removal.open}
          />
        </MoreMenu>
      )}
      {removal.dialog}
    </>
  );
}

/** What is done with the slide as a whole, whatever is selected on it. */
export function SlideActions({
  layout,
  slide,
  revision,
  onInsert,
  onMove,
  onDelete,
  t,
  ...state
}: {
  layout: SlideLayout;
  slide: SlideView;
  revision: string;
  isUnsaved: boolean;
  disabled: boolean;
  onInsert: Insert;
  onMove(offset: number): void;
  onDelete(): void;
  t: Translate;
}) {
  return (
    <Toolbar label={t("slides.slideActions")}>
      <Additions
        {...state}
        label={t("slides.insertSlide")}
        choices={layout.layouts.map((entry, index) => ({
          id: entry.id,
          label: entry.name || t("slides.layout", { number: index + 1 }),
          operation: { type: "insertSlide", after: slide.id, layout: entry.id },
        }))}
        onAdd={(operation) => onInsert([operation])}
        t={t}
      />
      <Additions
        {...state}
        label={t("slides.addElement")}
        choices={[
          {
            id: "text",
            label: t("slides.add.text"),
            operation: {
              type: "addText",
              slide: slide.id,
              frame: centered(layout, 0.5, 0.15),
              text: t("slides.newText"),
            },
          },
          ...ADDED_SHAPES.map((shape) => ({
            id: shape,
            label: t(`slides.add.${shape}`),
            operation: {
              type: "addShape",
              slide: slide.id,
              frame: centered(layout, 0.25, 0.25),
              shape,
            },
          })),
        ]}
        onAdd={(operation) => onInsert([operation], slide)}
        t={t}
      />
      <SlideMenu
        {...state}
        slide={slide}
        slideCount={layout.slides.length}
        revision={revision}
        onMove={onMove}
        onDuplicate={() => onInsert([{ type: "duplicateSlide", id: slide.id }])}
        onDelete={onDelete}
        t={t}
      />
    </Toolbar>
  );
}
