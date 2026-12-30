import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Button,
  ProseCell,
  ProseHeaderCell,
  ProseTable,
  ReadingBlock,
  ScrollFrame,
  ScrollRegion,
  ScrollShadow,
} from "@flame/ui";
import { space, surface } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

const styles = stylex.create({
  line: { display: "block", whiteSpace: "nowrap", fontVariantNumeric: "tabular-nums" },
  column: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1,
    alignItems: "start",
    maxHeight: "14rem",
    scrollPaddingBlock: space.s10,
  },
  row: { display: "flex", width: "max-content", gap: space.s1, padding: space.s2 },
  strip: { scrollPaddingInline: space.s10, maxWidth: "100%" },
  table: { maxHeight: "16rem" },
  head: { position: "sticky", top: 0, backgroundColor: surface.canvas },
});

export function ReadingBlockExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [long, setLong] = useState(variant === views.scrolling.id);
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <ReadingBlock
        label={copy.readerTitle}
        focusMode={variant === views.selectableText.id ? "always" : "overflow"}
      >
        {long ? copy.readerJournal : copy.readerBody}
      </ReadingBlock>
      <Button
        size="sm"
        variant="tertiary"
        aria-expanded={long}
        onClick={() => {
          setLong(!long);
          observe("expanded", !long);
        }}
      >
        {long ? copy.lessText : copy.moreText}
      </Button>
    </div>
  );
}

function months(locale: LabLocale) {
  const format = new Intl.DateTimeFormat(locale, { month: "long", timeZone: "UTC" });
  return Array.from({ length: 12 }, (_, i) => format.format(Date.UTC(2026, i, 1)));
}

function MonthButtons({ locale, observe }: LabExampleProps) {
  const [picked, setPicked] = useState(0);
  return months(locale).map((month, i) => (
    <Button
      key={month}
      size="sm"
      aria-pressed={picked === i}
      variant={picked === i ? "tertiary" : "ghost"}
      onClick={() => {
        setPicked(i);
        observe("month", i + 1);
      }}
    >
      {month}
    </Button>
  ));
}

export function ScrollRegionExample(props: LabExampleProps) {
  const copy = foundationMessages[props.locale];
  if (props.variant === views.monthLinks.id) {
    return (
      <ScrollRegion label={copy.month} focusMode="overflow" data-focus-inset="">
        <div {...stylex.props(styles.row)}>
          <MonthButtons {...props} />
        </div>
      </ScrollRegion>
    );
  }
  const times = copy.readerJournal.split("\n\n").map((entry) => entry.split("\n")[0]);
  return (
    <p>
      <ScrollRegion
        as="span"
        label={copy.crossingTimes}
        focusMode="overflow"
        data-focus-inset=""
        styles={styles.line}
      >
        {times.join("   ·   ")}
      </ScrollRegion>
    </p>
  );
}

export function ScrollFrameExample({ locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  return (
    <ScrollFrame
      role="region"
      aria-label={copy.ferryTraffic}
      pinnedHeader
      contentElement={<ProseTable />}
      {...stylex.props(styles.table)}
    >
      <thead {...stylex.props(styles.head)}>
        <tr>
          <ProseHeaderCell scope="col">{copy.month}</ProseHeaderCell>
          <ProseHeaderCell scope="col">{copy.passengers}</ProseHeaderCell>
          <ProseHeaderCell scope="col">{copy.bikes}</ProseHeaderCell>
        </tr>
      </thead>
      <tbody>
        {months(locale).map((name, i) => (
          <tr key={name}>
            <ProseHeaderCell scope="row">{name}</ProseHeaderCell>
            <ProseCell>{310 + i * 9}</ProseCell>
            <ProseCell>{i * 5}</ProseCell>
          </tr>
        ))}
      </tbody>
    </ScrollFrame>
  );
}

export function ScrollShadowExample(props: LabExampleProps) {
  const column = props.variant === views.downScroll.id;
  const strip = useRef<HTMLDivElement>(null);
  return (
    <ScrollShadow
      ref={strip}
      hideScrollBar
      orientation={column ? "vertical" : "horizontal"}
      role="group"
      aria-label={foundationMessages[props.locale].month}
      {...stylex.props(column ? styles.column : styles.strip)}
    >
      {column ? (
        <MonthButtons {...props} />
      ) : (
        <div {...stylex.props(styles.row)}>
          <MonthButtons {...props} />
        </div>
      )}
    </ScrollShadow>
  );
}
