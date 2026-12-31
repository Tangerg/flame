import * as stylex from "@stylexjs/stylex";
import { useRef, useState, type RefCallback } from "react";
import { ListRow } from "../basic/list-row";
import { Metadata } from "../basic/metadata";
import { RecordDisclosure } from "./record-disclosure";
import {
  RecordBody,
  RecordExcerpt,
  RecordGroup,
  RecordSummary,
} from "../basic/records";
import { ResultPager, resultPage, type PageDirection } from "./result-pager";
import { SearchField } from "../basic/search-field";
import { layout } from "../tokens.stylex";
import { literalPhrase, MarkedPhrase } from "../basic/text-match";

const styles = stylex.create({
  index: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    gap: layout.controlGap,
  },
});

/** Each text has a stable, readable address which can itself be searched. */
export interface TextIndexProps {
  items: readonly { id: string; text: string }[];
  locale: string;
  labels: Record<PageDirection, string> & {
    search: string;
    clear: string;
    empty: string;
    pages: string;
  };
}

/** One text. Without words to unfold it is a plain row, which only the pager focuses. */
function TextRow({
  ref,
  id,
  text,
  query,
  phrase,
}: {
  ref?: RefCallback<HTMLElement>;
  id: string;
  text: string;
  query: string;
  phrase: RegExp | undefined;
}) {
  const address = <RecordExcerpt query={query}>{id}</RecordExcerpt>;
  if (!text.trim()) {
    return (
      <ListRow ref={ref} tabIndex={ref && -1}>
        <RecordSummary title={address} />
      </ListRow>
    );
  }
  return (
    <RecordDisclosure
      triggerRef={ref}
      title={<RecordExcerpt query={query}>{text}</RecordExcerpt>}
      description={address}
    >
      <RecordBody>
        <MarkedPhrase text={text} phrase={phrase} />
      </RecordBody>
    </RecordDisclosure>
  );
}

/** A local search over addressable text, with the full original behind each excerpt. */
export function TextIndex({ items, locale, labels }: TextIndexProps) {
  const [search, setSearch] = useState("");
  const [requested, setPage] = useState(0);
  const first = useRef<HTMLElement>(null);
  const takeFirst = (row: HTMLElement | null) => {
    first.current = row;
  };
  const phrase = literalPhrase(search);
  const {
    items: shown,
    page,
    controls,
  } = resultPage({
    items: phrase
      ? items.filter(({ id, text }) => phrase.test(id + " " + text))
      : items,
    page: requested,
    size: 25,
    locale,
    onPageChange: setPage,
  });
  return (
    <div {...stylex.props(styles.index)}>
      <SearchField
        aria-label={labels.search}
        clearLabel={labels.clear}
        value={search}
        onValueChange={(value) => {
          setSearch(value);
          setPage(0);
        }}
      />
      {shown.length ? (
        <RecordGroup variant="list">
          {shown.map(({ id, text }, index) => (
            <TextRow
              key={id}
              ref={index === 0 ? takeFirst : undefined}
              id={id}
              text={text}
              query={search}
              phrase={phrase}
            />
          ))}
        </RecordGroup>
      ) : (
        <Metadata role="status">{labels.empty}</Metadata>
      )}
      <ResultPager
        label={labels.pages}
        labels={labels}
        start={{ page, first }}
        {...controls}
      />
    </div>
  );
}
