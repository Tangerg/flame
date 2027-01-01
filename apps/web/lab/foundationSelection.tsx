import { Quote } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Checkbox,
  ContextMenu,
  MenuActions,
  Panel,
  PassageReader,
  ReaderDialog,
  SelectionBar,
  SelectionPopover,
  type Passage,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const prose = stylex.create({
  text: { whiteSpace: "pre-wrap", lineHeight: 1.65, overflowWrap: "anywhere" },
});

export function SelectionPopoverExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const source = useRef<HTMLElement>(null);
  const scroll = useRef<HTMLDivElement>(null);
  const [excerpt, setExcerpt] = useState("");
  const [pending, setPending] = useState("");
  const long = variant === views.scrolling.id;
  const text = long ? copy.readerJournal : copy.readerBody;

  function capture(start: Element) {
    const reader = source.current;
    const selection = document.getSelection();
    const range = selection?.getComposedRanges()[0];
    const value = selection?.toString();
    if (
      !reader?.contains(start) ||
      !range ||
      !value?.trim() ||
      !reader.contains(range.startContainer) ||
      !reader.contains(range.endContainer)
    ) {
      return null;
    }
    return { reader, range, value, viewport: long ? scroll.current : null };
  }
  function read(value: string) {
    setExcerpt(value);
    observe("view.length", value.length);
  }

  return (
    <>
      <div ref={scroll} {...stylex.props(styles.scroll)}>
        <ContextMenu>
          <ContextMenu.Trigger
            onOpenForTarget={(_target, article) => {
              setPending(capture(article)?.value ?? "");
              return true;
            }}
          >
            <article
              ref={source}
              tabIndex={0}
              data-copyable=""
              aria-label={copy.readerTitle}
              {...stylex.props(prose.text)}
            >
              {text}
            </article>
          </ContextMenu.Trigger>
          <ContextMenu.Popover aria-label={copy.readerTitle} finalFocus={source}>
            <ContextMenu.Menu>
              <MenuActions
                items={[
                  {
                    id: "read",
                    label: pending ? copy.readSelection : copy.openReader,
                    icon: Quote,
                    onAfterClose: () => read(pending || text),
                  },
                ]}
              />
            </ContextMenu.Menu>
          </ContextMenu.Popover>
        </ContextMenu>
      </div>
      <SelectionPopover
        capture={capture}
        actions={[{ id: "read", label: copy.readSelection, glyph: Quote, run: read }]}
      />
      <ReaderDialog
        title={copy.readerTitle}
        open={!!excerpt}
        closeLabel={copy.close}
        finalFocus={source}
        onClose={() => setExcerpt("")}
      >
        {excerpt}
      </ReaderDialog>
    </>
  );
}

function useExcerpt({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const opener = useRef<HTMLButtonElement>(null);
  const [excerpt, setExcerpt] = useState<string>();
  return {
    view(text: string, disabledReason?: string) {
      return {
        label: copy.readSelection,
        icon: Quote,
        disabledReason,
        onClick(button: HTMLButtonElement) {
          opener.current = button;
          setExcerpt(text);
          observe("view.length", text.length);
        },
      };
    },
    dialog: (
      <ReaderDialog
        title={copy.readSelection}
        open={!!excerpt}
        closeLabel={copy.close}
        finalFocus={opener}
        onClose={() => setExcerpt(undefined)}
      >
        {excerpt}
      </ReaderDialog>
    ),
  };
}

export function PassageReaderExample(props: LabExampleProps) {
  const { locale, variant, observe } = props;
  const copy = foundationMessages[locale];
  const { view, dialog } = useExcerpt(props);
  const [passage, setPassage] = useState<Passage | undefined>(() => {
    if (variant === views.range.id) return { firstLine: 16, lastLine: 20 };
    if (variant === views.characters.id) {
      return { firstLine: 8, lastLine: 8, firstColumn: 1, lastColumn: locale === "en" ? 12 : 4 };
    }
  });
  function nameOf({ firstLine, lastLine, firstColumn, lastColumn }: Passage) {
    const title =
      firstColumn !== undefined
        ? copy.passageColumns
        : firstLine === lastLine
          ? copy.lineNumber
          : copy.lineRange;
    return title
      .replace("{first}", String(firstLine))
      .replace("{last}", String(lastLine))
      .replace("{from}", String(firstColumn))
      .replace("{to}", String(lastColumn));
  }
  return (
    <>
      <div {...stylex.props(styles.scroll)}>
        <Panel label={copy.readerTitle}>
          <PassageReader
            text={copy.readerJournal}
            label={copy.readerTitle}
            nameOf={nameOf}
            passage={passage}
            onPassageChange={(next) => {
              setPassage(next);
              observe("selection", next ? nameOf(next) : "none");
            }}
            actions={{
              clearLabel: copy.clearSelection,
              items: (_, excerpt) => [view(excerpt)],
            }}
          />
        </Panel>
      </div>
      {dialog}
    </>
  );
}

export function SelectionBarExample(props: LabExampleProps) {
  const { locale, variant, observe } = props;
  const copy = foundationMessages[locale];
  const { view, dialog } = useExcerpt(props);
  const notes = [copy.bankFerry, copy.bankPier, copy.bankBirds];
  const [selected, setSelected] = useState([0, 1]);
  const [current, setCurrent] = useState(0);
  const source = useRef<HTMLSpanElement>(null);
  return (
    <>
      <div {...stylex.props(styles.stack)}>
        {notes.map((note, index) => (
          <Checkbox
            key={note}
            ref={index === current ? source : undefined}
            checked={selected.includes(index)}
            onCheckedChange={(checked) => {
              setCurrent(index);
              setSelected(checked ? [...selected, index] : selected.filter((i) => i !== index));
              observe("check", checked);
            }}
          >
            {note}
          </Checkbox>
        ))}
        {!!selected.length && (
          <SelectionBar
            label={copy.selectedAmount.replace("{count}", String(selected.length))}
            clearLabel={copy.clearSelection}
            returnFocus={source}
            onClear={() => {
              setSelected([]);
              observe("clear");
            }}
            actions={[
              view(
                notes.filter((_, i) => selected.includes(i)).join("\n"),
                variant === views.disabled.id && selected.length > 1 ? copy.onlyOneNote : undefined,
              ),
            ]}
          />
        )}
      </div>
      {dialog}
    </>
  );
}
