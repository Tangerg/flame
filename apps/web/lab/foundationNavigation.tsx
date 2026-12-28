import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  CellJump,
  ItemStepper,
  JumpRail,
  LocationLinks,
  PageLinks,
  PageOverview,
  PageStepper,
  ViewSwitcher,
} from "@flame/ui";
import { leading, space } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

const styles = stylex.create({
  journal: {
    display: "flex",
    alignItems: "center",
    gap: space.s3,
    height: "min(20rem,80dvh)",
  },
  entry: {
    display: "grid",
    minWidth: 0,
    maxWidth: "32ch",
    gap: space.s3,
    lineHeight: leading.prose,
    justifyItems: "start",
  },
  cells: {
    display: "grid",
    gridTemplateColumns: "repeat(3, minmax(0, 1fr))",
    gap: space.s1,
    maxWidth: "18rem",
  },
  cellJump: { display: "flex", justifyContent: "flex-end", gridColumn: "1 / -1" },
});

function pageName(locale: LabLocale, page: number) {
  return locale === "en" ? "Page " + page : "第 " + page + " 页";
}

function usePages({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [page, setPage] = useState(1);
  return {
    page,
    labels: { page: copy.page, previous: copy.previousPage, next: copy.nextPage },
    onPageChange(next: number) {
      setPage(next);
      observe("page", next);
    },
  };
}

export function JumpRailExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [current, setCurrent] = useState("2");
  const notes = copy.readerJournal.split("\n\n");
  const day = new Intl.DateTimeFormat(locale, { month: "short", day: "numeric", timeZone: "UTC" });
  const items = Array.from(
    { length: notes.length * (variant === views.scrolling.id ? 10 : 1) },
    (_, i) => {
      const [time, description] = notes[i % notes.length]!.split("\n");
      const date = day.format(Date.UTC(2026, 4, 1 + Math.floor(i / notes.length)));
      return { id: String(i), title: date + " " + time, description };
    },
  );
  const note = items[Number(current)]!;
  const atEnd = note === items.at(-1);
  return (
    <div {...stylex.props(styles.journal)}>
      <JumpRail
        label={copy.readerTitle}
        itemLabel={(position) => copy.jumpNote.replace("{n}", String(position))}
        current={current}
        items={items}
        onJump={(id, gesture) => {
          setCurrent(id);
          observe(gesture, Number(id) + 1);
        }}
      />
      <article {...stylex.props(styles.entry)}>
        <strong>{note.title}</strong>
        <p>{note.description}</p>
        <Button
          variant="tertiary"
          size="sm"
          onClick={() => {
            const next = atEnd ? items[0]! : items.at(-1)!;
            setCurrent(next.id);
            observe("jump", Number(next.id) + 1);
          }}
        >
          {atEnd ? copy.jumpFirst : copy.jumpLast}
        </Button>
      </article>
    </div>
  );
}

export function PageStepperExample(props: LabExampleProps) {
  const stepper = usePages(props);
  return <PageStepper {...stepper} pages={props.variant === views.compact.id ? 8 : 1250} />;
}

export function PageOverviewExample(props: LabExampleProps) {
  const { locale, variant } = props;
  const copy = foundationMessages[locale];
  const stepper = usePages(props);
  const pages = variant === views.scrolling.id ? 100 : 17;
  return (
    <div {...stylex.props(foundationStyles.row)}>
      <PageStepper {...stepper} pages={pages} />
      <PageOverview
        page={stepper.page}
        pages={pages}
        reviewed={new Set([1, 2, 4, 7, 8, 14, pages])}
        selected={new Set([2, 5, 6, 14, 16])}
        labels={{
          open: copy.overview,
          page: (index) => pageName(locale, index),
          reviewed: copy.reviewed,
          selected: copy.selected,
        }}
        onPageChange={stepper.onPageChange}
      />
    </div>
  );
}

export function PageLinksExample({ variant, locale, observe }: LabExampleProps) {
  const [page, setPage] = useState(4);
  return (
    <PageLinks
      pages={variant === views.compact.id ? [2, 4, 7] : [2, 3, 4, 5, 7, 8, 13, 21]}
      locale={locale}
      label={foundationMessages[locale].relatedPages}
      pageLabel={(index) => pageName(locale, index)}
      currentPage={page}
      disabled={variant === views.disabled.id}
      onPageChange={(next) => {
        setPage(next);
        observe("page", next);
      }}
    />
  );
}

const targets = ["A1", "B7", "C25", "K128", "Y294", "AB11"];

export function LocationLinksExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [current, setCurrent] = useState("B7");
  const ids = variant === views.compact.id ? targets.slice(0, 3) : targets;
  return (
    <LocationLinks
      label={copy.relatedCells}
      items={ids.map((id) => ({
        id,
        shortLabel: id,
        label: copy.cell + " " + id,
        current: id === current ? "location" : undefined,
      }))}
      onOpen={(next) => {
        setCurrent(next);
        observe("location", next);
      }}
    />
  );
}

export function ItemStepperExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("1");
  const month = new Intl.DateTimeFormat(locale, { month: "long", timeZone: "UTC" });
  const items = Array.from({ length: variant === views.searched.id ? 12 : 3 }, (_, i) => ({
    value: String(i + 1),
    label: month.format(Date.UTC(2026, i, 1)),
    keywords: [String(i + 1)],
  }));
  return (
    <ItemStepper
      items={items}
      labels={{ current: copy.month, previous: copy.previousMonth, next: copy.nextMonth }}
      value={value}
      search={{ label: copy.findMonth, empty: copy.noMonths }}
      onValueChange={(next) => {
        setValue(next);
        observe("month", next);
      }}
    />
  );
}

export function ViewSwitcherExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("trace");
  const items = [
    "trace",
    "metrics",
    "logs",
    "diagnostics",
    "notifications",
    "usageByModel",
    "storage",
    "status",
  ] as const;
  return (
    <ViewSwitcher
      label={copy.views}
      allLabel={copy.allViews}
      items={items
        .slice(0, variant === views.compact.id ? 3 : items.length)
        .map((id) => ({ value: id, label: copy[id] }))}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        observe("view", next);
      }}
    />
  );
}

const cells = ["A1", "B1", "C1", "A2", "B2", "C2", "A3", "B3", "C3"];

export function CellJumpExample({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("B2");
  const buttons = useRef<(HTMLElement | null)[]>([]);
  function select(next: string) {
    setValue(next);
    observe("cell", next);
  }
  return (
    <div {...stylex.props(styles.cells)}>
      <div {...stylex.props(styles.cellJump)}>
        <CellJump
          address={value}
          labels={{ open: copy.jumpCell + " · " + value, field: copy.cell, go: copy.go }}
          onJump={(address) => {
            const next = address.toUpperCase();
            const target = buttons.current[cells.indexOf(next)];
            if (!target) {
              observe("invalid");
              return copy.cellRange;
            }
            select(next);
            target.focus();
            return undefined;
          }}
        />
      </div>
      {cells.map((cell, index) => (
        <Button
          key={cell}
          ref={(node) => {
            buttons.current[index] = node;
          }}
          variant={value === cell ? "tertiary" : "ghost"}
          fullWidth
          aria-current={value === cell ? "location" : undefined}
          onClick={() => select(cell)}
        >
          {cell}
        </Button>
      ))}
    </div>
  );
}
