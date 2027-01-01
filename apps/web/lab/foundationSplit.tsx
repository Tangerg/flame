import * as stylex from "@stylexjs/stylex";
import { Copy, FileText, X } from "@flame/icons/react";
import {
  Button,
  Drawer,
  HoverTrack,
  Icon,
  MoreMenu,
  NavRow,
  PaneSplit,
  Retained,
  SegmentedControl,
  SplitView,
  TextArea,
  vocab,
  type SplitSelection,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import { useState } from "react";
import { RecordPanelExample } from "./foundationHistory";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  frame: { display: "flex", width: "100%", height: "min(22rem,75dvh)" },
  editor: { flex: 1, minHeight: 0, resize: "none" },
  pair: {
    display: "flex",
    width: "100%",
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.s2,
    height: "min(20rem, 84dvh)",
  },
  pages: { display: "grid", width: "100%", height: "min(16rem, 60dvh)" },
  page: { display: "flex", gridArea: "1 / 1", minHeight: 0 },
  drawer: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingInline: layout.controlGap,
    paddingBlockStart: space.s14,
  },
  close: { position: "absolute", insetBlockStart: space.s3, insetInlineEnd: space.s3 },
  note: {
    display: "flex",
    height: "100%",
    flexDirection: "column",
    gap: space.s2,
    padding: space.s2,
    overflowWrap: "anywhere",
  },
});

export function PaneSplitExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const withRecords = variant === views.withRecords.id;
  const slides = variant === views.slides.id;
  const [open, setOpen] = useState(variant !== views.collapsed.id);
  const [width, setWidth] = useState<number | null>(null);
  const [first = "", second = ""] = copy.readerJournal.split("\n\n");
  const editor = (label: string, text: string) => (
    <label {...stylex.props(styles.note)}>
      {label}
      <TextArea defaultValue={text} fullWidth rows={3} {...stylex.props(styles.editor)} />
    </label>
  );
  return (
    <div {...stylex.props(styles.pair)}>
      <Button
        size="sm"
        variant="tertiary"
        aria-expanded={open}
        onClick={() => {
          setOpen(!open);
          observe("expanded", !open);
        }}
      >
        {open ? copy.paneHide : copy.paneShow}
      </Button>
      <PaneSplit
        edge={slides ? "start" : "end"}
        slide={slides ? "drawer" : "none"}
        shows={open ? "both" : "main"}
        side={withRecords ? editor(copy.note, "") : editor(copy.bankPier, second)}
        width={width}
        defaultWidth={232}
        minWidth={92}
        minMainWidth={92}
        onWidthCommit={(next) => {
          setWidth(next);
          observe("width", next);
        }}
        resizeLabel={copy.paneResize}
      >
        {withRecords ? (
          <RecordPanelExample locale={locale} variant={views.eventList.id} observe={observe} />
        ) : (
          editor(copy.bankFerry, first)
        )}
      </PaneSplit>
    </div>
  );
}

export function RetainedExample({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const pages = [copy.bankFerry, copy.bankPier];
  const [page, setPage] = useState(copy.bankFerry);
  return (
    <div {...stylex.props(styles.pair)}>
      <SegmentedControl
        aria-label={copy.readerTitle}
        value={page}
        options={pages.map((name) => ({ value: name, label: name }))}
        onValueChange={(name) => {
          setPage(name);
          observe("page", name);
        }}
      />
      <div {...stylex.props(styles.pages)}>
        {pages.map((name) => (
          <Retained key={name} shown={page === name} {...stylex.props(styles.page)}>
            <TextArea
              aria-label={name}
              defaultValue={copy.readerJournal}
              fullWidth
              rows={3}
              {...stylex.props(styles.editor)}
            />
          </Retained>
        ))}
      </div>
    </div>
  );
}

export function DrawerExample({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const names = [copy.bankFerry, copy.bankPier, copy.bankBirds];
  const [open, setOpen] = useState(false);
  const [current, setCurrent] = useState(copy.bankFerry);
  return (
    <Drawer
      label={copy.splitNotes}
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        observe("open", next);
      }}
      trigger={
        <Button size="sm" variant="tertiary">
          {copy.splitNotes}
        </Button>
      }
      closeButton={
        <Button
          size="sm"
          variant="ghost"
          isIconOnly
          aria-label={copy.close}
          {...stylex.props(styles.close)}
        >
          <Icon glyph={X} />
        </Button>
      }
    >
      <div {...stylex.props(styles.drawer)}>
        <HoverTrack>
          <div {...stylex.props(vocab.column)}>
            {names.map((name) => (
              <NavRow
                key={name}
                icon={FileText}
                active={current === name}
                aria-current={current === name ? "page" : undefined}
                onClick={() => {
                  setCurrent(name);
                  setOpen(false);
                  observe("page", name);
                }}
              >
                {name}
              </NavRow>
            ))}
          </div>
        </HoverTrack>
      </div>
    </Drawer>
  );
}

export function SplitViewExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const names = [
    copy.bankFerry,
    copy.bankPier,
    copy.bankBirds,
    copy.glanceGangway,
    copy.glanceRails,
    copy.glanceBuoy,
    copy.glanceSandbar,
    copy.glanceLight,
  ];
  const rows = copy.readerJournal.split("\n\n");
  const [notes, setNotes] = useState(() =>
    Array.from(
      { length: variant === views.onePane.id ? 1 : variant === views.split.id ? 3 : names.length },
      (_, index) => index,
    ),
  );
  const [selection, select] = useState<SplitSelection>({
    active: "0",
    beside: variant === views.split.id ? "1" : undefined,
  });
  return (
    <div {...stylex.props(styles.frame)}>
      <SplitView
        label={copy.readerTitle}
        allLabel={copy.splitNotes}
        splitLabel={copy.splitShow}
        singleLabel={copy.splitHide}
        closeLabel={(title) => copy.close + " " + title}
        selection={selection}
        onSelectionChange={(next) => {
          select(next);
          observe("active", next.active);
          observe("beside", next.beside ?? null);
        }}
        items={notes.map((note) => ({
          id: String(note),
          title: names[note] ?? copy.note + " " + (note + 1),
          icon: FileText,
          text: rows[note]?.split("\n")[1] ?? "",
        }))}
        onClose={(id) => {
          const left = notes.filter((note) => String(note) !== id);
          const shown = [selection.active, selection.beside].filter((view) => view !== id);
          const next = shown[0] ?? left[0];
          if (next === undefined) return;
          setNotes(left);
          select({ active: String(next), beside: shown[1] });
          observe("closed", id);
        }}
        add={{
          label: copy.navNewNote,
          onAdd: (beside) => {
            const note = notes.at(-1)! + 1;
            setNotes([...notes, note]);
            select({ active: String(note), beside });
          },
        }}
      >
        {(item) => (
          <>
            <TextArea
              aria-label={item.title}
              defaultValue={item.text}
              rows={3}
              fullWidth
              {...stylex.props(styles.editor)}
            />
            <SplitView.Actions>
              <MoreMenu label={copy.more}>
                <MoreMenu.Item
                  icon={Copy}
                  label={copy.copy}
                  onClick={() => observe("copied", item.id)}
                />
              </MoreMenu>
            </SplitView.Actions>
          </>
        )}
      </SplitView>
    </div>
  );
}
