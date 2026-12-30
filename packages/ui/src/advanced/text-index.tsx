import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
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
  pageSize?: number;
  labels: Record<PageDirection, string> & {
    search: string;
    clear: string;
    empty: string;
    pages: string;
  };
}

/** A local search over addressable text, with the full original behind each excerpt. */
export function TextIndex({
  items,
  locale,
  pageSize = 25,
  labels,
}: TextIndexProps) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const first = useRef<HTMLElement>(null);
  const phrase = literalPhrase(search);
  const { items: shown, controls } = resultPage({
    items: phrase
      ? items.filter(({ id, text }) => phrase.test(id + " " + text))
      : items,
    page,
    size: pageSize,
    locale,
    first,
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
          {shown.map(({ id, text }, index) => {
            const address = <RecordExcerpt query={search}>{id}</RecordExcerpt>;
            const readable = !!text.trim();
            const target =
              index === 0
                ? (node: HTMLElement | null) => {
                    first.current = node;
                  }
                : undefined;
            return (
              <ListRow
                key={id}
                ref={readable ? undefined : target}
                tabIndex={!readable && index === 0 ? -1 : undefined}
              >
                {readable ? (
                  <RecordDisclosure
                    triggerRef={target}
                    title={<RecordExcerpt query={search}>{text}</RecordExcerpt>}
                    description={address}
                  >
                    <RecordBody>
                      <MarkedPhrase text={text} phrase={phrase} />
                    </RecordBody>
                  </RecordDisclosure>
                ) : (
                  <RecordSummary title={address} />
                )}
              </ListRow>
            );
          })}
        </RecordGroup>
      ) : (
        <Metadata role="status">{labels.empty}</Metadata>
      )}
      <ResultPager label={labels.pages} labels={labels} {...controls} />
    </div>
  );
}
